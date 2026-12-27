package relay

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

var errTargetMismatch = errors.New("this database belongs to another Firebase project or owner; verify -db, -project and -owner")

// Claim the singleton before opening the client. Two processes racing on a new
// database cannot both win. A network failure must never release the binding.
func bindTarget(ctx context.Context, db *sql.DB, project, uid string) error {
	_, err := db.ExecContext(ctx, `INSERT INTO relay_binding(singleton,project,uid)
        VALUES(1,?,?) ON CONFLICT(singleton) DO NOTHING`, project, uid)
	if err != nil {
		return fmt.Errorf("bind relay target: %w", err)
	}
	var matches bool
	if err := db.QueryRowContext(ctx, "SELECT project=? AND uid=? FROM relay_binding WHERE singleton=1", project, uid).Scan(&matches); err != nil {
		return fmt.Errorf("verify relay target: %w", err)
	}
	if !matches {
		return errTargetMismatch
	}
	return nil
}
