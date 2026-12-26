package generator

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
)

const fourTurns = `[{"line":0,"effect":"advance","prior":"none","evidence":"승객이 기차를 발견한다."},{"line":1,"effect":"advance","prior":"none","evidence":"출발을 제안한다."},{"line":2,"effect":"advance","prior":"none","evidence":"승강장을 묻는다."},{"line":3,"effect":"advance","prior":"none","evidence":"승강장 번호를 답한다."}]`

func releaseFixtures(n int) []wire.Practice {
	fixtures := make([]wire.Practice, n)
	for i := range fixtures {
		fixtures[i].Lines = []wire.Line{{Text: "Our train!"}, {Text: "Let's go!"}, {Text: "Which platform?"}, {Text: "Three."}}
	}
	return fixtures
}

const acceptedRelease = `{"index":0,"accepted":true,"reason":"","turns":` + fourTurns + `,"checks":{"roles":{"ok":true,"evidence":"질문과 응답의 화자가 일치합니다."},"naturalness":{"ok":true,"evidence":"기다려 달라는 표현과 응답이 자연스럽습니다."},"translation":{"ok":true,"evidence":"한국어가 요청의 의미를 유지합니다."},"metadata":{"ok":true,"evidence":"제목과 분류가 대화의 목적에 맞습니다."}}}`

func TestReleasePromptIncludesFinalPractices(t *testing.T) {
	practices := []wire.Practice{{
		ID: "id1", Lang: "ja", Title: "수업 시간 변경", Category: "학교·학습", Situation: "수업 시간을 조정한다",
		Tags: []string{"수업"}, CreatedAt: 1,
		Lines: []wire.Line{{Mine: true, Text: "変えよう。", Reading: "かえよう。", Translation: "바꾸자.", Uses: []wire.Usage{}}},
	}}
	prompt, err := ReleasePrompt(practices)
	if err != nil {
		t.Fatal(err)
	}
	_, data, found := strings.Cut(prompt, "Release data: ")
	var got []wire.Practice
	if !found || json.Unmarshal([]byte(data), &got) != nil || !reflect.DeepEqual(got, practices) {
		t.Fatalf("incorrect release data: %s", data)
	}
	prompt, err = ReleasePrompt(nil)
	if err != nil || !strings.HasSuffix(prompt, "Release data: []") {
		t.Fatalf("incorrect empty release data: %v %s", err, prompt)
	}
}

func TestCheckRelease(t *testing.T) {
	rejected := strings.Replace(acceptedRelease, `"index":0,"accepted":true,"reason":""`,
		`"index":1,"accepted":false,"reason":"제목이 실제 행동과 다릅니다."`, 1)
	rejected = strings.Replace(rejected, `"metadata":{"ok":true`, `"metadata":{"ok":false`, 1)
	got, err := CheckRelease("["+rejected+","+acceptedRelease+"]", releaseFixtures(2))
	if err != nil || len(got) != 2 || got[0] != "" || got[1] != "제목이 실제 행동과 다릅니다." {
		t.Fatalf("unexpected decisions: %v %v", got, err)
	}
	if _, err := CheckRelease("[]", nil); err != nil {
		t.Fatal(err)
	}
	for _, entry := range []string{
		`null`,
		`{}`,
		`{"index":0,"accepted":true,"reason":""}`,
		strings.Replace(acceptedRelease, `"index":0`, `"index":0,"index":0`, 1),
		strings.Replace(acceptedRelease, `"index":0`, `"index":1`, 1),
		strings.Replace(acceptedRelease, `"accepted":true`, `"accepted":false`, 1),
		strings.Replace(acceptedRelease, `"reason":""`, `"reason":"오류"`, 1),
		strings.Replace(acceptedRelease, `"roles":{"ok":true`, `"roles":{"ok":false`, 1),
		strings.Replace(acceptedRelease, `"roles":{"ok":true`, `"roles":{"ok":null`, 1),
		strings.Replace(acceptedRelease, `"roles":{"ok":true`, `"roles":{"extra":1,"ok":true`, 1),
		strings.Replace(acceptedRelease, `"translation":{`, `"other":{`, 1),
		strings.Replace(acceptedRelease, `"질문과 응답의 화자가 일치합니다."`, `null`, 1),
		strings.Replace(acceptedRelease, `"질문과 응답의 화자가 일치합니다."`, `"no evidence"`, 1),
		strings.Replace(acceptedRelease, `"질문과 응답의 화자가 일치합니다."`, `""`, 1),
	} {
		if _, err := CheckRelease("["+entry+"]", releaseFixtures(1)); err == nil {
			t.Errorf("accepted invalid release entry: %s", entry)
		}
	}
	if _, err := CheckRelease("["+acceptedRelease+","+acceptedRelease+"]", releaseFixtures(2)); err == nil {
		t.Fatal("accepted duplicate index")
	}
	if _, err := CheckRelease("null", nil); err == nil {
		t.Fatal("accepted null report")
	}

}

func TestMalformedReleaseRetriesOnlyTheJudge(t *testing.T) {
	rejected := strings.Replace(acceptedRelease, `"accepted":true,"reason":""`, `"accepted":false,"reason":"제목 오류"`, 1)
	rejected = strings.Replace(rejected, `"metadata":{"ok":true`, `"metadata":{"ok":false`, 1)
	for _, tc := range []struct {
		name, first, next string
		budget            bool
		calls             int
		wantErr           bool
	}{
		{"recover", "[]", releaseApproval(1), true, 2, false},
		{"stop", "[]", "[]", true, 2, true},
		{"limit", "[]", "", false, 1, true},
		{"reject", "[" + rejected + "]", "", true, 1, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db := studyDB(t, filepath.Join(t.TempDir(), "study.db"))
			calls := 0
			s := StockSource{Planned: true, BeforeGroup: func(n int) error {
				if n != 1 || !tc.budget {
					return errors.New("budget")
				}
				return nil
			}, Request: func(context.Context, string) (string, error) {
				calls++
				if calls == 1 {
					return tc.first, nil
				}
				return tc.next, nil
			}}
			results, err := s.session(db, "en", "release-test").judge(t.Context(), releaseFixtures(1), nil)
			if (err != nil) != tc.wantErr || calls != tc.calls || (tc.name == "reject" && results[0] != "제목 오류") {
				t.Fatal(results, err, calls)
			}
		})
	}
}

func TestEvidencedRejectionSurvivesUnrelatedCitationCaseError(t *testing.T) {
	// The metadata verdict is conclusive even when another turn quotes an
	// earlier sentence with the wrong initial capitalization.
	items := releaseFixtures(1)
	items[0].Lines[1].Text = "Could I see how the large fits over my fleece first?"
	turns := strings.Replace(fourTurns,
		`{"line":2,"effect":"advance","prior":"none","evidence":"승강장을 묻는다."}`,
		`{"line":2,"effect":"advance","prior":"supported","source":1,"quote":"could I see how the large fits over my fleece first?","evidence":"앞선 요청에 동의한다."}`, 1)
	base := strings.Replace(acceptedRelease, fourTurns, turns, 1)
	rejected := strings.Replace(base, `"accepted":true,"reason":""`, `"accepted":false,"reason":"이전 핏 확인 과제와 반복된다."`, 1)
	rejected = strings.Replace(rejected, `"metadata":{"ok":true`, `"metadata":{"ok":false`, 1)
	for _, tc := range []struct {
		name, report string
		calls        int
		reject       bool
	}{
		{"evidenced rejection", rejected, 1, true},
		{"sentence initial case only", base, 1, false},
		{"invalid approval", strings.Replace(base, "the large fits", "the medium fits", 1), 2, false},
		{"unevidenced rejection", strings.Replace(rejected, `"metadata":{"ok":false,"evidence":"제목과 분류가 대화의 목적에 맞습니다."`, `"metadata":{"ok":false,"evidence":"no evidence"`, 1), 2, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db := studyDB(t, filepath.Join(t.TempDir(), "study.db"))
			calls := 0
			s := StockSource{Planned: true, Request: func(context.Context, string) (string, error) {
				calls++
				if calls == 1 {
					return "[" + tc.report + "]", nil
				}
				return "[" + acceptedRelease + "]", nil
			}}
			got, err := s.session(db, "en", "case-error").judge(t.Context(), items, nil)
			if err != nil || calls != tc.calls || len(got) != 1 || (got[0] != "") != tc.reject {
				t.Fatal(got, err, calls)
			}
		})
	}
}

func TestReleaseTurnEvidence(t *testing.T) {
	const original = `{"line":3,"effect":"advance","prior":"none","evidence":"승강장 번호를 답한다."}`
	fixtures := releaseFixtures(1)
	fixtures[0].Lines[2].Text = "The blue line leaves at three."
	fixtures[0].Lines[2].Translation = "파란색 노선은 세 시에 출발합니다."
	fixtures[0].Lines[3].Text = "Three? I heard thirteen."
	check := func(turn string) error {
		_, err := CheckRelease("["+strings.Replace(acceptedRelease, original, turn, 1)+"]", fixtures)
		return err
	}
	const valid = `{"line":3,"effect":"confirm","trigger":"I heard thirteen","prior":"supported","source":2,"quote":"at three","evidence":"세 시를 열세 시로 들어서 시각을 재확인한다."}`
	if err := check(valid); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{
		strings.Replace(valid, `"source":2`, `"source":3`, 1),
		strings.Replace(valid, `"source":2`, `"source":-1`, 1),
		strings.Replace(valid, `"source":2,`, "", 1),
		strings.Replace(valid, "at three", "세 시", 1),
		strings.Replace(valid, "at three", "at five", 1),
		strings.Replace(valid, "at three", "", 1),
		strings.Replace(valid, `"trigger":"I heard thirteen",`, "", 1),
		strings.Replace(valid, "I heard thirteen", "I heard five", 1),
		strings.Replace(valid, "confirm", "advance", 1),
		strings.Replace(valid, `"prior":"supported"`, `"prior":"none"`, 1),
		strings.Replace(original, `"prior":"none",`, "", 1),
		strings.Replace(valid, `"line":3`, `"line":2`, 1),
		`{"line":3,"effect":"reference","evidence":"근거가 없다."}`,
		`{"line":3,"effect":"advance","prior":"none","evidence":"OK"}`,
		`{"line":3,"effect":"unknown","evidence":"불명"}`,
	} {
		if err := check(bad); err == nil {
			t.Errorf("accepted invalid turn: %s", bad)
		}
	}
	if _, err := CheckRelease("["+strings.Replace(acceptedRelease, fourTurns, "[]", 1)+"]", fixtures); err == nil {
		t.Fatal("accepted missing reviews")
	}
}

func TestNegativeTurnDeterminesReleaseEvenWhenAllFourChecksPass(t *testing.T) {
	for _, effect := range []string{"unsupported", "redundant"} {
		bad := strings.Replace(`"line":3,"effect":"advance","prior":"none"`, "advance", "redundant", 1)
		if effect == "unsupported" {
			bad = strings.Replace(`"line":3,"effect":"advance","prior":"none"`, "none", "unsupported", 1)
		}
		report := strings.Replace(acceptedRelease, `"line":3,"effect":"advance","prior":"none"`, bad, 1)
		if _, err := CheckRelease("["+report+"]", releaseFixtures(1)); err == nil {
			t.Fatal("accepted contradictory verdict", effect)
		}
		report = strings.Replace(report, `"accepted":true,"reason":""`, `"accepted":false,"reason":"앞선 발화와 연결되지 않는다."`, 1)
		got, err := CheckRelease("["+report+"]", releaseFixtures(1))
		if err != nil || got[0] == "" {
			t.Fatal(got, err)
		}
	}
}

// Illustrate the difference between a judgment about the speaker's knowledge
// and one about the information added by the reply. The model supplies the
// semantic verdict. The local check must enforce it independently of fluency.
func TestReleasePrerequisiteEvidence(t *testing.T) {
	for _, tc := range []struct {
		name, question, answer, judgment string
		reject                           bool
	}{
		{"missing destination", "I'm going home. Should I change here?", "Yes. Your stop is on the left.",
			`{"line":1,"effect":"advance","prior":"unknown","evidence":"목적지를 몰라 어느 방향으로 갈지 결정할 수 없다."}`, true},
		{"missing constraint", "Can you pick one that fits my budget?", "Yes, this one is in your price range.",
			`{"line":1,"effect":"advance","prior":"unknown","evidence":"상대방의 예산을 모르므로 가격대가 맞다고 단정할 수 없다."}`, true},
		{"identified option", "I'm headed to Green Park. Should I change here?", "Yes. The tram for Green Park leaves from here.",
			`{"line":1,"effect":"advance","prior":"supported","source":0,"quote":"Green Park","evidence":"목적지를 듣고 그곳으로 가는 교통편을 알려 준다."}`, false},
		{"shared visible object", "Does this one come in blue?", "Yes, it does.",
			`{"line":1,"effect":"advance","prior":"none","evidence":"함께 보는 물건의 재고를 직원이 직접 안내한다."}`, false},
		{"clarification", "I'm going home. Should I change here?", "Which station do you need?",
			`{"line":1,"effect":"advance","prior":"none","evidence":"안내에 필요한 목적지를 먼저 묻는다."}`, false},
		{"conditional advice", "Should I change here?", "Only if you're going downtown.",
			`{"line":1,"effect":"advance","prior":"none","evidence":"목적지를 단정하지 않고 조건에 따라 답한다."}`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := wire.Practice{Lines: []wire.Line{{Text: tc.question, Mine: true}, {Text: tc.answer}}}
			turns := `[{"line":0,"effect":"advance","prior":"none","evidence":"상대방에게 질문한다."},` + tc.judgment + `]`
			report := "[" + strings.Replace(acceptedRelease, fourTurns, turns, 1) + "]"
			if tc.reject {
				if _, err := CheckRelease(report, []wire.Practice{p}); err == nil {
					t.Fatal("accepted an unresolved prerequisite")
				}
				report = strings.Replace(report, `"accepted":true,"reason":""`, `"accepted":false,"reason":"답변에 필요한 정보가 없다."`, 1)
			}
			reasons, err := CheckRelease(report, []wire.Practice{p})
			if err != nil || (reasons[0] != "") != tc.reject {
				t.Fatal(reasons, err)
			}
		})
	}
}

func TestSurplusNeverConsumesTheLastReleaseCall(t *testing.T) {
	db := studyDB(t, filepath.Join(t.TempDir(), "stock.db"))
	calls := 0
	source := StockSource{Planned: true, BeforeGroup: func(n int) error {
		t.Fatalf("unnecessary reservation for %d calls", n)
		return errors.New("insufficient budget")
	}, Request: func(context.Context, string) (string, error) {
		calls++
		return releaseApproval(2), nil
	}}
	r := source.session(db, "en", "pool")
	r.slots = 2
	items := releaseFixtures(3)
	for i := range items {
		items[i].Category = categories[i]
		items[i].Situation = categories[i]
		items[i].Lines[0].Uses = []wire.Usage{{Sense: categories[i]}}
	}
	if err := r.applyCorrections(t.Context(), nil, items, []string{"", "교정: 번역 수정", ""}); err != nil {
		t.Fatal(err)
	}
	decisions, err := r.judge(t.Context(), items, nil)
	if err != nil || calls != 1 || len(decisions) != 3 || decisions[0] != "" || decisions[1] != "" || decisions[2] == "" {
		t.Fatal(calls, decisions, err)
	}
}

func TestSpeechCitationCasingIsLimitedToTheStartOfTheTurn(t *testing.T) {
	for _, tc := range []struct {
		quote string
		valid bool
	}{
		{"The gallery", true}, {"the gallery", true}, {"at Noon", true}, {"at noon", false}, {"the Gallery", false}, {"the museum", false}, {"", false},
	} {
		if got := citesSpeech("The gallery opens at Noon.", tc.quote); got != tc.valid {
			t.Errorf("%q: got %v", tc.quote, got)
		}
	}
}
