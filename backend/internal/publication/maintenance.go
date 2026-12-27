package publication

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

func validBudgetDay(lang, day string) bool {
	_, err := time.Parse(time.DateOnly, day)
	return studyLanguage(lang) && err == nil
}

func DailyCallsForDay(ctx context.Context, db *sql.DB, lang, day string) (int, error) {
	if !validBudgetDay(lang, day) {
		return 0, errors.New("invalid budget language or day")
	}
	var calls int
	err := db.QueryRowContext(ctx, `SELECT calls FROM daily_call_budget WHERE lang=? AND day=?`, lang, day).Scan(&calls)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return calls, err
}

var ErrDailyCalls = errors.New("daily ACP call limit reached")

func claimDailyCall(ctx context.Context, db dayReader, lang, day string, limit int) error {
	if !validBudgetDay(lang, day) {
		return errors.New("invalid budget language or day")
	}
	if limit <= 0 {
		return ErrDailyCalls
	}
	var calls int
	err := db.QueryRowContext(ctx, `INSERT INTO daily_call_budget(lang,day,calls)
        VALUES(?,?,1) ON CONFLICT(lang,day) DO UPDATE SET calls=calls+1
        WHERE calls < ? RETURNING calls`, lang, day, limit).Scan(&calls)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrDailyCalls
	}
	return err
}

func studyLanguage(lang string) bool { return lang == "en" || lang == "ja" }
