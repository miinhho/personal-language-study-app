package review

import (
	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
	"strings"
	"testing"
)

var exchange = []wire.Line{{Mine: true}, {Mine: false}}

const approveLesson = `{"listeners":[["친구"],["나"]],"quotedAudience":[],"categoryConflict":"","participants":["친구","나"],"literal":"Meeting","setup":"","dialogue":"","cards":"","replace":false}`

func TestEveryReviewViewMustPass(t *testing.T) {
	for _, field := range []string{"setup", "dialogue", "cards"} {
		key := `"` + field + `":""`
		issue := strings.Replace(approveLesson, key, `"`+field+`":"repair"`, 1)
		if v, err := Parse(issue, exchange); err != nil || v.Decision != "revise" || v.Feedback != "repair" {
			t.Fatal(v, err)
		}
		if _, err := Parse(strings.Replace(approveLesson, key+",", "", 1), exchange); err == nil {
			t.Fatal(field)
		}
	}
	if _, err := Parse(strings.Replace(approveLesson, "false", "true", 1), exchange); err == nil {
		t.Fatal("unexplained rejection")
	}
}

func TestAuditIncludesSilentAddressees(t *testing.T) {
	raw := strings.Replace(approveLesson, `["친구","나"]`, `["친구","나","직원"]`, 1)
	v, err := Parse(raw, exchange)
	if err != nil || v.Decision != "revise" || !strings.Contains(v.Feedback, "직원") {
		t.Fatal(v, err)
	}
}

func TestCategoryConflictNeedsReplacementAndQuotedAudienceIsSeparate(t *testing.T) {
	raw := strings.Replace(approveLesson, `"quotedAudience":[]`, `"quotedAudience":["안내문 독자"]`, 1)
	if v, err := Parse(raw, exchange); err != nil || v.Decision != "approve" {
		t.Fatal(v, err)
	}
	raw = strings.Replace(raw, `"categoryConflict":""`, `"categoryConflict":"다른 분류의 활동"`, 1)
	if v, err := Parse(raw, exchange); err != nil || v.Decision != "reject" {
		t.Fatal(v, err)
	}
}

func TestOneBubbleCannotAddressTwoListeners(t *testing.T) {
	raw := strings.Replace(approveLesson, `[["친구"]`, `[["친구","직원"]`, 1)
	if _, err := Parse(raw, exchange); err == nil {
		t.Fatal("inconsistent cast accepted")
	}
	raw = strings.Replace(raw, `"participants":["친구","나"]`, `"participants":["친구","나","직원"]`, 1)
	if v, err := Parse(raw, exchange); err != nil || v.Decision != "revise" {
		t.Fatal(v, err)
	}
	if _, err := Parse(approveLesson, []wire.Line{{Mine: true}, {}, {Mine: true}}); err == nil {
		t.Fatal("missing line accepted")
	}
}

func TestInconsistentListenerAcrossTurnsRequiresFreshReview(t *testing.T) {
	raw := strings.Replace(approveLesson, `[["친구"],["나"]]`, `[["친구"],["나"],["직원"]]`, 1)
	if _, err := Parse(raw, []wire.Line{{Mine: true}, {}, {Mine: true}}); err == nil {
		t.Fatal("unknown live listener accepted")
	}
}

func TestListenersTrackSpeakerIdentityAcrossConsecutiveTurns(t *testing.T) {
	raw := strings.Replace(approveLesson, `[["친구"],["나"]]`, `[["친구"],["친구"],["나"]]`, 1)
	if v, err := Parse(raw, []wire.Line{{Mine: true}, {Mine: true}, {}}); err != nil || v.Decision != Approve {
		t.Fatal(v, err)
	}
	alternating := []wire.Line{{Mine: true}, {}, {Mine: true}}
	if _, err := Parse(raw, alternating); err == nil {
		t.Fatal("conflicting listener report was accepted")
	}
	corrected := strings.Replace(raw, `"dialogue":""`, `"dialogue":"발화자 표시가 잘못됨"`, 1)
	if v, err := Parse(corrected, alternating); err != nil || v.Decision != Revise {
		t.Fatal(v, err)
	}
}
