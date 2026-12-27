package review

import (
	"strings"
	"testing"

	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
)

func TestCorrectMeaningsRequiresOnlyDistinctLocalGlossChanges(t *testing.T) {
	p := wire.Practice{Lang: "en", Lines: []wire.Line{{Mine: true, Text: "🚆go, go now", Translation: "지금 떠나!",
		Uses:   []wire.Usage{{Start: 2, End: 4, Surface: "go", Meaning: "떠나다"}, {Start: 6, End: 8, Surface: "go", Meaning: "가다"}},
		Chunks: []wire.Usage{{Start: 6, End: 12, Surface: "go now", Meaning: "바로 가다"}}}, {}}}
	const word = `{"line":0,"start":6,"surface":"go","field":"meaning","replacement":"출발하다","reason":"단어"}`
	const chunk = `{"line":0,"surface":"go now","field":"meaning","replacement":"이제 출발해","reason":"구절"}`
	raw := strings.Replace(approveLesson, `"cards":[]`, `"cards":[`+word+","+chunk+"]", 1)
	v, err := Parse(t.Context(), nil, p, raw)
	if err != nil {
		t.Fatal(err)
	}
	d, ok := v.LocalEdit(p)
	if !ok || d.Lines[0].Uses[0].Meaning != "떠나다" || d.Lines[0].Uses[1].Meaning != "출발하다" || d.Lines[0].Chunks[0].Meaning != "이제 출발해" {
		t.Fatal(d)
	}
	for _, tc := range []struct{ from, to string }{
		{chunk, strings.Replace(word, "출발하다", "밖으로 나가다", 1)},
		{`"setup":""`, `"setup":"also fix"`},
		{`"dialogue":""`, `"dialogue":"also fix"`},
		{`["B","A"]`, `["B","A","C"]`},
		{`"replace":false`, `"replace":true`},
		{`"meaning","replacement":"이제 출발해"`, `"remove","replacement":""`},
		{"이제 출발해", "only English"},
		{"이제 출발해", "바로 가다!"},
	} {
		v, err := Parse(t.Context(), nil, p, strings.Replace(raw, tc.from, tc.to, 1))
		if err != nil {
			t.Fatal(tc, err)
		}
		if d, ok := v.LocalEdit(p); ok || len(d.Lines) > 0 {
			t.Fatal(tc, d)
		}
	}
	p.Lines[0].Translation = "지금 바로, 가다!"
	if _, ok := v.LocalEdit(p); ok {
		t.Fatal("stale translation")
	}
	if p.Lines[0].Uses[1].Meaning != "가다" || p.Lines[0].Chunks[0].Meaning != "바로 가다" {
		t.Fatal("mutated reviewed practice")
	}
}

func TestSetupEditRequiresAnIsolatedFindingAndUsableCorrection(t *testing.T) {
	p := wire.Practice{Lang: "en", Situation: "친구들이 만난다.", Lines: []wire.Line{{Mine: true, Text: "Here we go!"}, {Text: "Sure."}}}
	for _, tc := range []struct{ setup, correction, dialogue string }{
		{"timing", "", ""},
		{"timing", p.Situation, ""},
		{"timing", "Not Korean", ""},
		{"timing", "둘이 이야기한다.", "wrong translation"},
		{"", "둘이 이야기한다.", ""},
	} {
		raw := strings.NewReplacer(`"setup":""`, `"setup":"`+tc.setup+`","correctedSituation":"`+tc.correction+`"`, `"dialogue":""`, `"dialogue":"`+tc.dialogue+`"`).Replace(approveLesson)
		v, err := Parse(t.Context(), nil, p, raw)
		if tc.setup == "" {
			if err == nil {
				t.Fatal("accepted an unexplained replacement")
			}
			continue
		}
		if err != nil || v.Decision != Revise {
			t.Fatal(tc, err, v)
		}
		if _, ok := v.LocalEdit(p); ok {
			t.Fatal("bypassed editor", tc)
		}
	}
}
