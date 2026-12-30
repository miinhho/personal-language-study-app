package relay

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"cloud.google.com/go/firestore"
	"github.com/miinhho/personal-language-study-app/backend/internal/delivery"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type recoveryPoint struct {
	id, stream, digest string
	through            int64
}

// Persist the challenge before contacting the phone. Only the exclusive
// recovery command may advance the local receipt while this row is open.
func beginRecovery(ctx context.Context, db *sql.DB, restart bool) (recoveryPoint, error) {
	var p recoveryPoint
	err := db.QueryRowContext(ctx, "SELECT id,stream,through_seq,digest FROM pc_recovery WHERE finished=0").Scan(&p.id, &p.stream, &p.through, &p.digest)
	if !errors.Is(err, sql.ErrNoRows) {
		return p, err
	}
	p.stream, err = delivery.LatestBatchStream(ctx, db)
	if err != nil {
		return p, err
	}
	if restart {
		p.stream = ""
	}
	if p.stream != "" {
		p.through, p.digest, err = delivery.BatchHead(ctx, db, p.stream)
		if err != nil {
			return p, err
		}
	}
	var token [16]byte
	rand.Read(token[:])
	p.id = hex.EncodeToString(token[:])
	_, err = db.ExecContext(ctx, "INSERT INTO pc_recovery(id,stream,through_seq,digest) VALUES(?,?,?,?)", p.id, p.stream, p.through, p.digest)
	return p, err
}

// RecoverBatches exchanges a fresh challenge with the original installation.
// Never accept ACKs left in the ordinary mailbox as proof that a backup has data.
func RecoverBatches(ctx context.Context, db *sql.DB, project, uid string, replace bool) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	r, closeClient, err := connect(ctx, db, project, uid)
	if err != nil {
		return false, err
	}
	defer closeClient()
	ref := r.user.Collection("transport").Doc("recovery")
	doc, err := ref.Get(ctx)
	absent := status.Code(err) == codes.NotFound
	if err != nil && !absent {
		return false, err
	}
	if !absent {
		var id string
		e := db.QueryRowContext(ctx, "SELECT id FROM pc_recovery WHERE finished=0").Scan(&id)
		if e != nil && !errors.Is(e, sql.ErrNoRows) {
			return false, e
		}
		if replace || e != nil || doc.Data()["id"] != id {
			if !replace {
				return false, errors.New("another backup owns the request; use the original recovery database or -replace-recovery")
			}
			if err := r.removeChallenge(ctx, doc, "cancelled"); err != nil {
				return false, err
			}
			absent = true
		}
	}
	// A phone crossing the protocol boundary waits for the last legacy ACK
	// before it can supply a baseline. Never drain the normal V2 queue here.
	if err := pullQueue(ctx, r.pending(), r.receive); err != nil {
		return false, err
	}
	if replace {
		if _, err := db.ExecContext(ctx, "UPDATE pc_recovery SET finished=1 WHERE finished=0"); err != nil {
			return false, err
		}
	}
	if absent {
		var started bool
		if err := db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM uplink_batches) OR EXISTS(SELECT 1 FROM pc_recovery WHERE finished=0)").Scan(&started); err != nil {
			return false, err
		}
		if !started {
			active, err := r.downlinkActive(ctx)
			if err != nil {
				return false, err
			}
			if !active {
				_, err = db.ExecContext(ctx, "DELETE FROM pc_restore_guard")
				return err == nil, err
			}
		}
	}
	p, err := beginRecovery(ctx, db, replace)
	if err != nil {
		return false, err
	}
	if absent {
		_, err = ref.Create(ctx, map[string]any{"id": p.id, "stream": p.stream, "through": p.through, "digest": p.digest, "status": "requested"})
		return false, err
	}
	fields := doc.Data()
	stream, _ := fields["stream"].(string)
	if fields["through"] != p.through || fields["digest"] != p.digest || (p.stream != "" && stream != p.stream) {
		return false, errors.New("recovery checkpoint mismatch")
	}
	if fields["status"] == "cancelled" {
		return false, errors.New("recovery replacement interrupted: repeat -replace-recovery")
	}
	if fields["status"] == "requested" {
		return false, nil
	}
	last, ok := fields["last"].(int64)
	if !ok || last < p.through || !restoreID.MatchString(stream) || (fields["status"] != "ready" && fields["status"] != "closed") {
		return false, errors.New("invalid recovery manifest")
	}
	if err := checkBaseline(ctx, db, stream, fields["baseline"]); err != nil {
		return false, err
	}
	mailbox := r.user.Collection("pcRecovery").Doc(p.id).Collection("batches")
	through, headDigest, err := delivery.BatchHead(ctx, db, stream)
	if err != nil {
		return false, err
	}
	if through < p.through || through > last {
		return false, errors.New("inconsistent recovery range")
	}
	// A replacement may target the same installation. Require the handset
	// to prove the local checkpoint even when the request started at zero.
	// Closed means the prefix was already checked before mailbox cleanup.
	if p.through == 0 && through > 0 && fields["status"] != "closed" {
		checkpoint, err := mailbox.Doc(fmt.Sprintf("%s-%d", stream, through)).Get(ctx)
		if status.Code(err) == codes.NotFound {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		if checkpoint.Data()["digest"] != headDigest {
			return false, errors.New("recovery digest mismatch")
		}
	}
	for through < last {
		next := through + 1
		batch, e := mailbox.Doc(fmt.Sprintf("%s-%d", stream, next)).Get(ctx)
		if status.Code(e) == codes.NotFound {
			return false, nil
		}
		if e != nil {
			return false, e
		}
		if batch.Data()["acked"] != false {
			return false, errors.New("unexpected ACK ahead of local checkpoint")
		}
		if e = r.receiveBatch(ctx, batch); e != nil {
			return false, fmt.Errorf("restore batch %d: %w", next, e)
		}
		through = next
	}
	if err := delivery.CheckBatchGaps(ctx, db); err != nil {
		return false, err
	}
	if err := r.removeChallenge(ctx, doc, "closed"); err != nil {
		return false, err
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, "UPDATE pc_recovery SET finished=1 WHERE id=?", p.id); err != nil {
		return false, err
	}
	if _, err = tx.ExecContext(ctx, "DELETE FROM pc_restore_guard"); err != nil {
		return false, err
	}
	err = tx.Commit()
	return err == nil, err
}

// Batches cannot reconstruct missing events from before activation. Compare
// their immutable IDs with the handset's activation/restore snapshot first.
func checkBaseline(ctx context.Context, db *sql.DB, stream string, expected any) error {
	rows, err := db.QueryContext(ctx, "SELECT id FROM events WHERE json_extract(payload,'$.stream') IS NOT ? ORDER BY id", stream)
	if err != nil {
		return err
	}
	defer rows.Close()
	h := sha256.New()
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return err
		}
		fmt.Fprintln(h, id)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if expected != hex.EncodeToString(h.Sum(nil)) {
		return errors.New("history before this installation differs: select a matching backup")
	}
	return nil
}

func (r relay) removeChallenge(ctx context.Context, doc *firestore.DocumentSnapshot, terminal string) error {
	ref := doc.Ref
	fields := doc.Data()
	id, _ := fields["id"].(string)
	if !restoreID.MatchString(id) {
		return errors.New("invalid recovery identifier")
	}
	mailbox := r.user.Collection("pcRecovery").Doc(id).Collection("batches")
	guard := doc.UpdateTime
	// Fence off late writes before removing the temporary mailbox.
	if fields["status"] != terminal {
		result, err := ref.Update(ctx, []firestore.Update{{Path: "status", Value: terminal}}, firestore.LastUpdateTime(guard))
		if err != nil {
			return err
		}
		guard = result.UpdateTime
	}
	for {
		docs, e := mailbox.Limit(batchSize).Documents(ctx).GetAll()
		if e != nil {
			return e
		}
		if len(docs) == 0 {
			break
		}
		for _, b := range docs {
			// A crash after the SQLite commit can leave a pending body and parts.
			if err := r.clearRestore(ctx, b); err != nil {
				return err
			}
		}
	}
	_, err := ref.Delete(ctx, firestore.LastUpdateTime(guard))
	return err
}
