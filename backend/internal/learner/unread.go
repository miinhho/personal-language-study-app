package learner

import (
	"context"
	"database/sql"
)

// A progress snapshot can arrive before the open event. Only its opening
// timestamps count, even after undoing completion. Legacy opens use event time.
const openedAt = `CASE WHEN e.kind IN ('open','position','play','repeat','bookmark','completion')
 AND json_type(e.payload,'$.progress.firstAt')='integer'
 AND json_type(e.payload,'$.progress.lastAt')='integer'
 AND json_extract(e.payload,'$.progress.firstAt') BETWEEN 1 AND json_extract(e.payload,'$.progress.lastAt')
 AND json_extract(e.payload,'$.progress.lastAt')<=e.occurred_at
 THEN json_extract(e.payload,'$.progress.firstAt')
 WHEN e.kind='open' THEN coalesce(e.occurred_at,0) END`

const unopened = `NOT EXISTS (SELECT 1 FROM events e WHERE e.practice=p.id AND e.lang=p.lang AND (` + openedAt + `) IS NOT NULL)`

// UnopenedPredicate uses the practices alias p. Consumers selecting unread
// stock must use the same opening evidence as Unread.
const UnopenedPredicate = unopened

const unreadQuery = `SELECT count(*) FROM practices p WHERE p.lang=? AND ` + unopened

// Unread includes unsent practices. Neither delivery nor bookmarks consume stock.
func Unread(ctx context.Context, db interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, lang string) (int, error) {
	var n int
	err := db.QueryRowContext(ctx, unreadQuery, lang).Scan(&n)
	return n, err
}
