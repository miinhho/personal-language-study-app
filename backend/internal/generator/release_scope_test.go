package generator

import (
	"context"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestMalformedReleaseKeepsValidSiblings(t *testing.T) {
	db := studyDB(t, filepath.Join(t.TempDir(), "study.sqlite"))
	fixtures := releaseFixtures(4)
	for i, id := range []string{"frozen-rejection", "bad-report", "frozen-approval", "missing-report"} {
		fixtures[i].ID = id
	}
	rejected := strings.Replace(acceptedRelease, `"accepted":true,"reason":""`, `"accepted":false,"reason":"화자 오류"`, 1)
	rejected = strings.Replace(rejected, `"roles":{"ok":true`, `"roles":{"ok":false`, 1)
	approved := strings.Replace(acceptedRelease, `"index":0`, `"index":2`, 1)
	calls, budget := 0, 0
	src := StockSource{Planned: true, BeforeGroup: func(n int) error { budget += n; return nil }, Request: func(_ context.Context, prompt string) (string, error) {
		calls++
		if calls == 1 {
			return "[" + approved + `,{"index":1,"accepted":true},` + rejected + "]", nil
		}
		for _, unexpected := range []string{"frozen-rejection", "frozen-approval", "화자 오류"} {
			if strings.Contains(prompt, unexpected) {
				t.Fatalf("retried valid decision or leaked verdict: %s", unexpected)
			}
		}
		for _, want := range []string{"bad-report", "missing-report", "최근 상황", "보완할 목표"} {
			if !strings.Contains(prompt, want) {
				t.Fatalf("retry lost %s", want)
			}
		}
		retryReject := strings.Replace(rejected, `"index":0`, `"index":1`, 1)
		retryReject = strings.Replace(retryReject, "화자 오류", "추가 오류", 1)
		return "[" + retryReject + "," + acceptedRelease + "]", nil
	}}
	r := src.session(db, "en", "scoped-release")
	r.scenes = []sceneBrief{{Function: "보완할 목표"}}
	r.assigned["bad-report"] = r.scenes[0]
	r.assigned["frozen-rejection"] = sceneBrief{Function: "frozen-rejection"}
	got, err := r.judge(t.Context(), fixtures, []string{"최근 상황"})
	if err != nil || calls != 2 || budget != 1 || !slices.Equal(got, []string{"화자 오류", "", "", "추가 오류"}) {
		t.Fatal(got, err, calls, budget)
	}
	var scope string
	if err := db.QueryRowContext(t.Context(), `select payload from generation_history where run_id='scoped-release' and stage='release_scope'`).Scan(&scope); err != nil || scope != `["bad-report","missing-report"]` {
		t.Fatal(scope, err)
	}
}

func TestAmbiguousReleaseIndicesDoNotTriggerRevote(t *testing.T) {
	db := studyDB(t, filepath.Join(t.TempDir(), "study.sqlite"))
	for _, body := range []string{acceptedRelease, `{"index":9}`, `{"accepted":true}`, `{"index":0,"index":1}`} {
		calls := 0
		src := StockSource{Planned: true, Request: func(context.Context, string) (string, error) {
			calls++
			return "[" + acceptedRelease + "," + body + "]", nil
		}}
		got, err := src.session(db, "en", "ambiguous").judge(t.Context(), releaseFixtures(2), nil)
		if err == nil || got != nil || calls != 1 {
			t.Fatal(got, err, calls)
		}
	}
}
