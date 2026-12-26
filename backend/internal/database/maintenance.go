package database

import (
	"context"
	"database/sql"
	"errors"
)

// MaintenanceActive reports whether replenishment was started and has yet to
// reach its target. This intent survives worker restarts independently of leases.
func MaintenanceActive(ctx context.Context, db *sql.DB, lang string) (bool, error) {
	if !studyLanguage(lang) {
		return false, errors.New("invalid maintenance language")
	}
	var active bool
	err := db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM maintenance_state WHERE lang=?)", lang).Scan(&active)
	return active, err
}

// SetMaintenanceActive persists or clears the current replenishment intent.
func SetMaintenanceActive(ctx context.Context, db *sql.DB, lang string, active bool) error {
	if !studyLanguage(lang) {
		return errors.New("invalid maintenance language")
	}
	if active {
		_, err := db.ExecContext(ctx, "INSERT INTO maintenance_state(lang) VALUES(?) ON CONFLICT DO NOTHING", lang)
		return err
	}
	_, err := db.ExecContext(ctx, "DELETE FROM maintenance_state WHERE lang=?", lang)
	return err
}

// DailyCalls returns the number of calls charged on the current UTC day.
func DailyCalls(ctx context.Context, db *sql.DB, lang string) (int, error) {
	if !studyLanguage(lang) {
		return 0, errors.New("invalid budget language")
	}
	var calls int
	err := db.QueryRowContext(ctx, `SELECT calls FROM daily_call_budget
        WHERE lang=? AND utc_day=strftime('%Y-%m-%d','now')`, lang).Scan(&calls)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return calls, err
}

// ClaimDailyCall atomically charges one call before invoking the model. A false
// result means the UTC day's limit has already been reached. Charges are not
// refunded on errors or cancellation.
func ClaimDailyCall(ctx context.Context, db *sql.DB, lang string, limit int) (bool, error) {
	if !studyLanguage(lang) || limit <= 0 {
		return false, errors.New("invalid budget language or limit")
	}
	var calls int
	err := db.QueryRowContext(ctx, `INSERT INTO daily_call_budget(lang,utc_day,calls)
        VALUES(?,strftime('%Y-%m-%d','now'),1)
        ON CONFLICT(lang,utc_day) DO UPDATE SET calls=calls+1 WHERE calls < ?
        RETURNING calls`, lang, limit).Scan(&calls)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}
