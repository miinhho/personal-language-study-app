package generator

import (
	"fmt"
	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
	"strings"
	"testing"
)

func TestChunkHasItsOwnReviewAndDoesNotReplaceDictionaryWord(t *testing.T) {
	ctx, lex := t.Context(), lexicon(t)
	for _, decision := range []string{"ok", "교정: 번역을 수정하세요."} {
		p, err := Parse(ctx, lex, strings.NewReader(draft), "en")
		if err != nil {
			t.Fatal(err)
		}
		p.Lines[0].Text = "Our train leaves at six."
		p.Lines[2].Text = "🛤️ We can get on here."
		s := suggestions{}
		items := []wire.Practice{p}
		raw := fmt.Sprintf(`[{"index":0,"decision":%q,"chunks":[{"line":0,"surface":"Our train leaves","meaning":"우리 기차가 출발해요"},{"line":2,"surface":"get on","meaning":"타다"}]}]`, decision)
		if _, err := CheckReview(raw, 1); err != nil {
			t.Fatal(err)
		}
		if err := s.propose(ctx, lex, items, nil, raw); err != nil {
			t.Fatal(err)
		}
		if len(s[p.ID]) != 2 || s[p.ID][1].Usage.Start != 11 || len(items[0].Lines[0].Chunks) != 0 {
			t.Fatal(s)
		}
		s.confirm(items, `[{"index":0,"keep":[{"option":0,"line":0,"surface":"Our train leaves","meaning":"우리 기차가 출발해요"}]}]`)
		s.attach(&p)
		if err := p.Validate(); err != nil {
			t.Fatal(err)
		}
		if len(p.Lines[0].Chunks) != 1 || p.Lines[0].Chunks[0].Sense != "chunk:"+p.ID+":0:0:16" || len(p.Lines[2].Chunks) > 0 || p.Lines[0].Uses[0].Sense != "rail" {
			t.Fatal(p)
		}
	}
}

func TestBadContextQuotesNeverDisplaceVerifiedContent(t *testing.T) {
	p := wire.Practice{ID: "p", Lang: "en", Lines: []wire.Line{{Text: "The train is here, the train is here."}}}
	for _, surface := range []string{"he train", "train is", "train", "The train is here, the train is here", "nothing here", "The trai"} {
		s := suggestions{}
		s.proposeChunks(p, []byte(fmt.Sprintf(`[{"line":0,"surface":%q,"meaning":"기차가 와요"}]`, surface)))
		if len(s) != 0 {
			t.Fatal(surface, s)
		}
	}
}

func TestSelfContainedLearnerMoveStillNeedsIndependentApproval(t *testing.T) {
	p := wire.Practice{ID: "p", Lang: "ja", Lines: []wire.Line{{Mine: true, Text: "少し待ってもらえますか。"}}}
	s := suggestions{}
	s.proposeChunks(p, []byte(`[{"line":0,"surface":"少し待ってもらえますか","meaning":"잠깐 기다려 주시겠어요?"}]`))
	if len(s[p.ID]) != 1 || len(p.Lines[0].Chunks) != 0 {
		t.Fatal(s)
	}
	s.confirm([]wire.Practice{p}, `[{"index":0,"keep":[]}]`)
	if len(s[p.ID]) != 0 {
		t.Fatal(s)
	}
}
