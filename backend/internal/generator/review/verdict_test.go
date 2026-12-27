package review

import (
	"encoding/json/v2"
	"strings"
	"testing"

	"github.com/miinhho/personal-language-study-app/backend/internal/lessontest"
	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
)

var exchange = []wire.Line{{Mine: true}, {Mine: false}}

const approveLesson = `{"listeners":[["B"],["A"]],"quotedAudience":[],"categoryConflict":"","participants":["B","A"],"literal":"Meeting","setup":"","dialogue":"","cards":[],"replace":false}`

func parseText(t *testing.T, raw string, lines []wire.Line) (Verdict, error) {
	t.Helper()
	return Parse(t.Context(), lessontest.Lexicon(t), wire.Practice{Lang: "en", Lines: lines}, raw)
}

func TestEveryReviewViewMustPass(t *testing.T) {
	for _, field := range []string{"setup", "dialogue"} {
		key := `"` + field + `":""`
		issue := strings.Replace(approveLesson, key, `"`+field+`":"repair"`, 1)
		if v, err := parseText(t, issue, exchange); err != nil || v.Decision != "revise" || v.Feedback != "repair" {
			t.Fatal(v, err)
		}
		if _, err := parseText(t, strings.Replace(approveLesson, key+",", "", 1), exchange); err == nil {
			t.Fatal(field)
		}
	}
	if _, err := parseText(t, strings.Replace(approveLesson, "false", "true", 1), exchange); err == nil {
		t.Fatal("unexplained rejection")
	}
}

func TestAuditIncludesSilentAddressees(t *testing.T) {
	raw := strings.Replace(approveLesson, `["B","A"]`, `["B","A","C"]`, 1)
	v, err := parseText(t, raw, exchange)
	if err != nil || v.Decision != "revise" || !strings.Contains(v.Feedback, "C") {
		t.Fatal(v, err)
	}
}

func TestCategoryConflictNeedsReplacementAndQuotedAudienceIsSeparate(t *testing.T) {
	raw := strings.Replace(approveLesson, `"quotedAudience":[]`, `"quotedAudience":["안내문 독자"]`, 1)
	if v, err := parseText(t, raw, exchange); err != nil || v.Decision != "approve" {
		t.Fatal(v, err)
	}
	raw = strings.Replace(raw, `"categoryConflict":""`, `"categoryConflict":"다른 분류의 활동"`, 1)
	if v, err := parseText(t, raw, exchange); err != nil || v.Decision != "reject" {
		t.Fatal(v, err)
	}
}

func TestOneBubbleCannotAddressTwoListeners(t *testing.T) {
	raw := strings.Replace(approveLesson, `[["B"]`, `[["B","C"]`, 1)
	if _, err := parseText(t, raw, exchange); err == nil {
		t.Fatal("inconsistent cast accepted")
	}
	raw = strings.Replace(raw, `"participants":["B","A"]`, `"participants":["B","A","C"]`, 1)
	if v, err := parseText(t, raw, exchange); err != nil || v.Decision != "revise" {
		t.Fatal(v, err)
	}
	if _, err := parseText(t, approveLesson, []wire.Line{{Mine: true}, {}, {Mine: true}}); err == nil {
		t.Fatal("missing line accepted")
	}
}

func TestInconsistentListenerAcrossTurnsRequiresFreshReview(t *testing.T) {
	raw := strings.Replace(approveLesson, `[["B"],["A"]]`, `[["B"],["A"],["C"]]`, 1)
	if _, err := parseText(t, raw, []wire.Line{{Mine: true}, {}, {Mine: true}}); err == nil {
		t.Fatal("unknown live listener accepted")
	}
}

func TestListenersTrackSpeakerIdentityAcrossConsecutiveTurns(t *testing.T) {
	raw := strings.Replace(approveLesson, `[["B"],["A"]]`, `[["B"],["B"],["A"]]`, 1)
	if v, err := parseText(t, raw, []wire.Line{{Mine: true}, {Mine: true}, {}}); err != nil || v.Decision != Approve {
		t.Fatal(v, err)
	}
	alternating := []wire.Line{{Mine: true}, {}, {Mine: true}}
	if _, err := parseText(t, raw, alternating); err == nil {
		t.Fatal("conflicting listener report was accepted")
	}
	corrected := strings.Replace(raw, `"dialogue":""`, `"dialogue":"발화자 표시가 잘못됨"`, 1)
	if v, err := parseText(t, corrected, alternating); err != nil || v.Decision != Revise {
		t.Fatal(v, err)
	}
}

func TestOnlyGroundedCardFindingsReachEditor(t *testing.T) {
	lines := []wire.Line{{Mine: true, Text: "I can stay here.", Chunks: []wire.Usage{{Start: 6, End: 15, Surface: "stay here", Meaning: "여기 머무르다"}}}, {}}
	for _, tc := range []struct {
		field, surface, replacement string
		valid                       bool
	}{
		{"boundary", "stay here", "I can stay here.", true},
		{"boundary", "stay here", "stay here", false},
		{"boundary", "stay here", "stay there", false},
		{"meaning", "stay here", "여기 머무르다", false},
		{"missing", "stay here", "여기 머물다", false},
		{"missing", "there", "저기", false},
		{"missing", "I can stay here.", "여기 머무를 수 있어요.", true},
		{"remove", "stay here", "", true},
	} {
		line := 0
		finding := cardFinding{Line: &line, Surface: tc.surface, Field: tc.field, Replacement: tc.replacement, Reason: "explain"}
		data, err := json.Marshal([]cardFinding{finding})
		if err != nil {
			t.Fatal(err)
		}
		raw := strings.Replace(approveLesson, `"cards":[]`, `"cards":`+string(data), 1)
		v, err := parseText(t, raw, lines)
		if tc.valid != (err == nil) || err == nil && (v.Decision != Revise || !strings.Contains(v.Feedback, tc.surface)) {
			t.Fatal(tc, v, err)
		}
	}
}
