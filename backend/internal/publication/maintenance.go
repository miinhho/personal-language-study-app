package publication

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// The utc_day column is retained for compatibility. New claims use the
// caller's local calendar day, shared with the daily lesson plan.
func validBudgetDay(lang, day string) bool {
	_, err := time.Parse(time.DateOnly, day)
	return studyLanguage(lang) && err == nil
}

func DailyCallsForDay(ctx context.Context, db *sql.DB, lang, day string) (int, error) {
	if !validBudgetDay(lang, day) {
		return 0, errors.New("invalid budget language or day")
	}
	var calls int
	err := db.QueryRowContext(ctx, `SELECT calls FROM daily_call_budget WHERE lang=? AND utc_day=?`, lang, day).Scan(&calls)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return calls, err
}

func DailyCalls(ctx context.Context, db *sql.DB, lang string) (int, error) {
	return DailyCallsForDay(ctx, db, lang, time.Now().Format(time.DateOnly))
}

// ClaimDailyCallForDay atomically charges an attempted call. Failed calls
// remain charged, including after a restart.
func ClaimDailyCallForDay(ctx context.Context, db *sql.DB, lang, day string, limit int) (bool, error) {
	if !validBudgetDay(lang, day) || limit <= 0 {
		return false, errors.New("invalid budget language, day or limit")
	}
	var calls int
	err := db.QueryRowContext(ctx, `INSERT INTO daily_call_budget(lang,utc_day,calls)
        VALUES(?,?,1) ON CONFLICT(lang,utc_day) DO UPDATE SET calls=calls+1
        WHERE calls < ? RETURNING calls`, lang, day, limit).Scan(&calls)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

func ClaimDailyCall(ctx context.Context, db *sql.DB, lang string, limit int) (bool, error) {
	return ClaimDailyCallForDay(ctx, db, lang, time.Now().Format(time.DateOnly), limit)
}

func studyLanguage(lang string) bool { return lang == "en" || lang == "ja" }
