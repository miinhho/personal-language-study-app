package generator

import (
	"slices"
	"strings"
	"testing"

	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
)

func TestEnglishClauseProposals(t *testing.T) {
	for _, tc := range []struct {
		text        string
		want, avoid []string
	}{
		{"Prices fell because the supplier lowered its fees.", []string{"Prices fell", "because the supplier lowered its fees", "the supplier lowered its fees"}, nil},
		{"Could we leave earlier so we’re there before noon?", []string{"Could we leave earlier", "we’re there before noon", "leave earlier"}, []string{"we’re there", "Could we leave earlier so we’re there"}},
		{"I booked two seats so that we could sit together.", []string{"I booked two seats", "we could sit together"}, []string{"I booked two seats so that we"}},
		{"I thought that it was an invitation to speak.", []string{"it was an invitation to speak", "an invitation to speak"}, []string{"I thought that it"}},
		{"The clerk checked the order and the customer confirmed the total.", []string{"The clerk checked the order", "the customer confirmed the total"}, nil},
		{"Let me know whether the earlier bus is running.", []string{"the earlier bus is running"}, []string{"Let me know whether the earlier bus"}},
		{"We waited until the doors opened.", []string{"We waited", "the doors opened"}, nil},
		{"I was so surprised that she called.", []string{"she called"}, []string{"I was", "surprised that she called"}},
		{"Do you want that red bag?", nil, []string{"Do you want", "red bag"}},
		{"There was so much traffic that we arrived late.", []string{"we arrived late"}, []string{"There was", "much traffic that we arrived late"}},
		{"I stayed home because of the snow.", nil, []string{"of the snow"}},
		{"Should we meet after the last class?", nil, []string{"the last class"}},
		{"Can we eat before dinner and watch a movie?", []string{"watch a movie"}, []string{"dinner and watch a movie"}},
	} {
		t.Run(tc.text, func(t *testing.T) {
			var got []string
			for _, opt := range boundaryOptions(wire.Line{Text: tc.text}, 0, "en", 0) {
				if !strings.Contains(tc.text, opt.Surface) {
					t.Fatalf("nonliteral range %q", opt.Surface)
				}
				got = append(got, opt.Surface)
			}
			for _, s := range tc.want {
				if !slices.Contains(got, s) {
					t.Errorf("missing %q in %q", s, got)
				}
			}
			for _, s := range tc.avoid {
				if slices.Contains(got, s) {
					t.Errorf("unexpected %q in %q", s, got)
				}
			}
		})
	}
}
