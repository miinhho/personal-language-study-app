package generator

import (
	"context"
	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
	"slices"
	"strings"
	"testing"
)

func TestBoundaryOptionsCoverClausesAndCoordinatedActions(t *testing.T) {
	for _, tc := range []struct {
		lang, line string
		want       []string
	}{
		{"en", "Could we compare the tickets and choose a quiet seat?", []string{"Could we compare the tickets and choose a quiet seat?", "compare the tickets and choose a quiet seat", "choose a quiet seat"}},
		{"en", "I’ll text you after I get home.", []string{"I’ll text you", "after I get home"}},
		{"ja", "雨だけど、時間があれば、図書館に行こうね。明日はどう？", []string{"雨だけど", "時間があれば、図書館に行こうね", "図書館に行こうね", "明日はどう"}},
	} {
		got := clauseBoundaries(tc.line, tc.lang)
		for _, s := range tc.want {
			if !slices.Contains(got, s) {
				t.Errorf("missing %q in %v", s, got)
			}
		}
		for _, s := range got {
			if !strings.Contains(tc.line, s) {
				t.Fatalf("nonliteral %q", s)
			}
		}
	}
}

func TestRetryOnlyUnansweredDialogueAndRejoinOriginalIndexes(t *testing.T) {
	items := []wire.Practice{
		{ID: "a", Lang: "en", Lines: []wire.Line{{Text: "Take a seat.", Mine: true}}},
		{ID: "b", Lang: "en", Lines: []wire.Line{{Text: "Please come in.", Mine: true}}},
	}
	for _, bad := range []string{`{"index":1,"translations":{},"add":[]}`, `{"index":1,"translations":{"0":"Come in"}}`, `{"index":1,"chunks":[1]}`, `{"index":1}}`} {
		calls := 0
		run := StockSource{Annotate: func(_ context.Context, prompt string) (string, error) {
			calls++
			if calls == 1 {
				return `{"index":0,"translations":{"0":"앉으세요"}}` + "\n" + bad, nil
			}
			if strings.Contains(prompt, "Take a seat") || !strings.Contains(prompt, "Please come in") {
				t.Fatal("retry scope", prompt)
			}
			return `{"index":0,"translations":{"0":"들어오세요"}}`, nil
		}}.session(nil, "en", "retry")
		raw, err := run.collectAnnotations(t.Context(), items, suggestions{}, false)
		if err != nil || calls != 2 || !strings.Contains(raw, `"index":1`) || !strings.Contains(raw, "앉으세요") || !strings.Contains(raw, "들어오세요") {
			t.Fatal(raw, err, calls)
		}
	}
}

func TestProofRejectsMalformedKeepAndPreservesEmptyVote(t *testing.T) {
	for _, keep := range []string{`[0]`, `[null]`, `[{}]`, `null`, `[]`} {
		row := annotationRow{Keep: []byte(keep)}
		if row.valid(wire.Practice{}, "annotations", nil) != (keep == "[]") {
			t.Error(keep)
		}
	}
}

func TestContextualAlternativeSurvivesRejectedDictionarySense(t *testing.T) {
	p := wire.Practice{ID: "p", Lang: "en", Lines: []wire.Line{{Text: "Come in.", Mine: true}}}
	c := spanCandidate{Line: 0, Usage: wire.Usage{Start: 0, End: 7, Surface: "Come in", Meaning: "순위에 들다", Sense: "wrong"}}
	s := suggestions{"p": {c}}
	s.proposeChunks(p, []byte(`[{"line":0,"surface":"Come in","meaning":"들어오세요"}]`))
	if len(s["p"]) != 2 {
		t.Fatal(s)
	}
	s.confirm([]wire.Practice{p}, `{"index":0,"keep":[{"option":1,"line":0,"surface":"Come in","meaning":"들어오세요."}]}`)
	if len(s["p"]) != 1 || !strings.HasPrefix(s["p"][0].Usage.Sense, "chunk:") {
		t.Fatal(s)
	}
}

func TestKeyedReviewRequiresUnambiguousIndexes(t *testing.T) {
	var rows []annotationRow
	annotationRows(`{"2":{"keep":[]}}
{"1":{"index":3,"keep":[]}}
{"index":0,"keep":[]}
{"keep":[]}`, &rows)
	if len(rows) != 2 || *rows[0].Index != 2 || *rows[1].Index != 0 {
		t.Fatal(rows)
	}
}

func TestAmbiguousCardRequiresDefinitionEvidence(t *testing.T) {
	options := []spanCandidate{
		{Line: 0, Usage: wire.Usage{Surface: "pitch", Sense: "one"}, Gloss: "a playing field"},
		{Line: 0, Usage: wire.Usage{Surface: "pitch", Sense: "two"}, Gloss: "a brief persuasive presentation"},
	}
	if _, ok := resolveDefinition(options[:1], 0, "pitch", ""); ok {
		t.Fatal("missing definition evidence for a single option")
	}
	for _, quote := range []string{"", "a ", "unrelated"} {
		if _, ok := resolveDefinition(options, 0, "pitch", quote); ok {
			t.Fatal(quote)
		}
	}
	if c, ok := resolveDefinition(options, 0, "pitch", "persuasive presentation"); !ok || c.Usage.Sense != "two" {
		t.Fatal(c)
	}
}

func TestOnlyFreshProofCanApproveMeaningRepair(t *testing.T) {
	p := wire.Practice{ID: "p", Lang: "en", Lines: []wire.Line{{Text: "Come in.", Mine: true}}}
	items := []wire.Practice{p}
	const repair = `{"option":0,"line":0,"surface":"Come in","meaning":"들어오세요"}`
	for _, tc := range []struct {
		sense, fix string
		ok         bool
	}{
		{"chunk:p:0:0:7", repair, true},
		{"dict", repair, false},
		{"chunk:p:0:0:7", strings.Replace(repair, "Come in", "Go out", 1), false},
		{"chunk:p:0:0:7", repair + "," + repair, true},
		{"chunk:p:0:0:7", repair + "," + strings.Replace(repair, "들어오세요", "들어오십시오", 1), false},
	} {
		s := suggestions{"p": {{Line: 0, Usage: wire.Usage{Start: 0, End: 7, Surface: "Come in", Meaning: "나가세요", Sense: tc.sense}}}}
		pending := s.confirm(items, `{"index":0,"keep":[],"repairs":[`+tc.fix+`]}`)
		if len(s) != 0 || (len(pending) > 0) != tc.ok {
			t.Fatal("unsafe repair", tc)
		}
		if tc.ok {
			if len(pending["p"]) != 2 || pending["p"][1].Usage.Meaning != "나가세요" {
				t.Fatal("review must compare the original translation with the revision")
			}
			pending.confirm(items, `{"index":0,"keep":[`+repair+`]}`)
			if len(pending["p"]) != 1 || pending["p"][0].Usage.Meaning != "들어오세요" {
				t.Fatal(pending)
			}
		}
	}
}

func TestDictionaryApprovalHasPriorityRegardlessOfOrder(t *testing.T) {
	const word = `{"option":0,"line":0,"surface":"move on","meaning":"넘어가다"}`
	const phrase = `{"option":1,"line":0,"surface":"move on","meaning":"다음으로 가다"}`
	const other = `{"option":2,"line":0,"surface":"move on","meaning":"나아가다"}`
	options := []spanCandidate{
		{Usage: wire.Usage{End: 7, Surface: "move on", Sense: "dict", Meaning: "넘어가다"}},
		{Usage: wire.Usage{End: 7, Surface: "move on", Sense: "chunk:p", Meaning: "다음으로 가다"}},
		{Usage: wire.Usage{End: 7, Surface: "move on", Sense: "other", Meaning: "나아가다"}},
	}
	for _, order := range []string{word + "," + phrase, phrase + "," + word, word + "," + other + "," + phrase, phrase + "," + other + "," + word} {
		s := suggestions{"p": options}
		s.confirm([]wire.Practice{{ID: "p"}}, `{"index":0,"keep":[`+order+`]}`)
		if strings.Contains(order, other) {
			if len(s["p"]) != 0 {
				t.Fatal(order)
			}
		} else if len(s["p"]) != 1 || s["p"][0].Usage.Sense != "dict" {
			t.Fatal(order)
		}
	}
}

func TestBilingualProofBindsEvidenceToOfferedCard(t *testing.T) {
	options := []spanCandidate{{Line: 0, Usage: wire.Usage{Surface: "rail", Meaning: "철도"}}}
	for _, tc := range []struct {
		test string
		want bool
	}{{"", false}, {"unverified", false}, {"열차가 다니는 철도를 가리킨다.", true}} {
		row := annotationRow{Keep: []byte(`[{"line":0,"surface":"rail","meaning":"철도","test":"` + tc.test + `"}]`)}
		if row.valid(wire.Practice{}, "annotation_review", options) != tc.want {
			t.Error(tc)
		}
	}
	row := annotationRow{Keep: []byte("[]"), Repairs: []annotationVote{{Option: new(1), Line: new(0), Surface: "rail", Meaning: "철길"}}}
	if row.valid(wire.Practice{}, "annotations", options) {
		t.Fatal("checkpointed a repair to a nonexistent card")
	}
}

func TestRewordedVoteRequiresIndependentReview(t *testing.T) {
	cards := []spanCandidate{{Usage: wire.Usage{Surface: "Take care", Meaning: "잘 가", Sense: "chunk:1"}}}
	row := annotationRow{Keep: []byte(`[{"option":0,"line":0,"surface":"Take care","meaning":"몸조심해"}]`)}
	row.separateRevisions(cards)
	if string(row.Keep) != "[]" || len(row.Repairs) != 1 || !row.valid(wire.Practice{}, "annotations", cards) || row.valid(wire.Practice{}, "annotation_review", cards) {
		t.Fatal(row)
	}
}

func TestRetryBadOptionalReferencesWithoutLosingValidCards(t *testing.T) {
	p := wire.Practice{ID: "p", Lang: "en", Lines: []wire.Line{{Text: "Take a seat.", Mine: true}}}
	opts := suggestions{"p": {{Usage: wire.Usage{Surface: "seat"}, Gloss: "a chair"}}}
	calls := 0
	src := StockSource{Annotate: func(context.Context, string) (string, error) {
		calls++
		return `{"index":0,"translations":{"0":"앉으세요"},"chunks":[{"line":9,"surface":"Take a seat","meaning":"앉으세요"},{"line":0,"surface":"Take a seat","meaning":"sit"}],"add":[{"line":0,"surface":"seat","meaning":"자리","definition":"chair"},{"line":0,"surface":"seat","meaning":"지역구","definition":"district"}]}`, nil
	}}
	got, err := src.session(nil, "en", "bad-references").collectAnnotations(t.Context(), []wire.Practice{p}, opts, false)
	if err != nil || calls != 2 || !strings.Contains(got, "앉으세요") || !strings.Contains(got, "자리") || strings.Contains(got, "district") || strings.Contains(got, "sit") || strings.Contains(got, `"line":9`) {
		t.Fatal(got, calls, err)
	}
}

func TestFailedProofDoesNotEraseIndependentApprovals(t *testing.T) {
	cards := []spanCandidate{{Usage: wire.Usage{Surface: "take a seat", Meaning: "앉다", Sense: "chunk:1"}}}
	const invalid = `{"line":0,"surface":"another","meaning":"다른"}`
	for _, tc := range []struct {
		keep  string
		valid bool
	}{
		{"[" + invalid + "]", false},
		{`[{"line":0,"surface":"take a seat","meaning":"앉다"},` + invalid + "]", true},
	} {
		row := annotationRow{Keep: []byte(tc.keep)}
		if row.valid(wire.Practice{}, "annotations", cards) {
			t.Fatal("invalid first attempt")
		}
		if n := row.filterProof("annotations", cards, true); n != 1 {
			t.Fatal(n)
		}
		if row.valid(wire.Practice{}, "annotations", cards) != tc.valid {
			t.Fatal(row)
		}
		if tc.valid && (!strings.Contains(string(row.Keep), "앉다") || strings.Contains(string(row.Keep), "다른")) {
			t.Fatal(row)
		}
	}
}
