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
	const valid = `{"line":3,"effect":"confirm","trigger":"I heard thirteen","purpose":"탑승 시각을 잘못 들으면 열차를 놓친다.","prior":"supported","source":2,"quote":"at three","evidence":"승객이 놓치지 않으려고 출발 시각을 재확인한다."}`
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
		strings.Replace(valid, `"purpose":"탑승 시각을 잘못 들으면 열차를 놓친다.",`, "", 1),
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
