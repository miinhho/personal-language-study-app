package generator

import (
	"context"
	"database/sql"
)

// RefillPriority fills at most one available slot with a due or difficult
// expression. It leaves ordinary demand and existing inventory untouched.
func (source StockSource) RefillPriority(ctx context.Context, db, lexicon *sql.DB, lang string, target int) error {
	source.priorityOnly = true
	return source.Refill(ctx, db, lexicon, lang, target, 1)
}

func (source StockSource) refillPlan(ctx context.Context, db, lexicon *sql.DB, lang string, now int64, deferred map[string]int) (plan, error) {
	if source.priorityOnly {
		return planForPriorityRefill(ctx, db, lexicon, lang, now, deferred)
	}
	return planForRefill(ctx, db, lexicon, lang, now, deferred)
}
