package review

import (
	"strings"
	"testing"
)

const approveLesson = `{"listeners":[["친구"],["나"]],"quotedAudience":[],"categoryConflict":"","participants":["친구","나"],"literal":"Meeting","setup":"","dialogue":"","cards":"","replace":false}`

func TestEveryReviewViewMustPass(t *testing.T) {
	for _, field := range []string{"setup", "dialogue", "cards"} {
		key := `"` + field + `":""`
		issue := strings.Replace(approveLesson, key, `"`+field+`":"repair"`, 1)
		if v, err := Parse(issue, 2); err != nil || v.Decision != "revise" || v.Feedback != "repair" {
			t.Fatal(v, err)
		}
		if _, err := Parse(strings.Replace(approveLesson, key+",", "", 1), 2); err == nil {
			t.Fatal(field)
		}
	}
	if _, err := Parse(strings.Replace(approveLesson, "false", "true", 1), 2); err == nil {
		t.Fatal("unexplained rejection")
	}
}

func TestAuditIncludesSilentAddressees(t *testing.T) {
	raw := strings.Replace(approveLesson, `["친구","나"]`, `["친구","나","직원"]`, 1)
	v, err := Parse(raw, 2)
	if err != nil || v.Decision != "revise" || !strings.Contains(v.Feedback, "직원") {
		t.Fatal(v, err)
	}
}

func TestCategoryConflictNeedsReplacementAndQuotedAudienceIsSeparate(t *testing.T) {
	raw := strings.Replace(approveLesson, `"quotedAudience":[]`, `"quotedAudience":["안내문 독자"]`, 1)
	if v, err := Parse(raw, 2); err != nil || v.Decision != "approve" {
		t.Fatal(v, err)
	}
	raw = strings.Replace(raw, `"categoryConflict":""`, `"categoryConflict":"다른 분류의 활동"`, 1)
	if v, err := Parse(raw, 2); err != nil || v.Decision != "reject" {
		t.Fatal(v, err)
	}
}

func TestOneBubbleCannotAddressTwoListeners(t *testing.T) {
	raw := strings.Replace(approveLesson, `[["친구"]`, `[["친구","직원"]`, 1)
	if _, err := Parse(raw, 2); err == nil {
		t.Fatal("inconsistent cast accepted")
	}
	raw = strings.Replace(raw, `"participants":["친구","나"]`, `"participants":["친구","나","직원"]`, 1)
	if v, err := Parse(raw, 2); err != nil || v.Decision != "revise" {
		t.Fatal(v, err)
	}
	if _, err := Parse(approveLesson, 3); err == nil {
		t.Fatal("missing line accepted")
	}
}

func TestInconsistentListenerAcrossTurnsRequiresFreshReview(t *testing.T) {
	raw := strings.Replace(approveLesson, `[["친구"],["나"]]`, `[["친구"],["나"],["직원"]]`, 1)
	if _, err := Parse(raw, 3); err == nil {
		t.Fatal("unknown live listener accepted")
	}
}
