package studytools

import (
	"os"
	"testing"

	"github.com/miinhho/personal-language-study-app/backend/internal/database"
)

// BenchmarkPipelineSearch measures repeated requests through the service's read-only connection.
// Pin the same public sense IDs across builds so a ranking change cannot change the workload.
func BenchmarkPipelineSearch(b *testing.B) {
	path := os.Getenv("STUDY_LOOKUP_DB")
	if path == "" {
		b.Skip("set STUDY_LOOKUP_DB to the full pipeline dictionary")
	}
	db, err := database.OpenLexicon(b.Context(), path)
	if err != nil {
		b.Fatal(err)
	}
	defer db.Close()

	// The numerical sense of cardinal has 412 neighbors in the pinned OEWN edition.
	const dense = "en-fe07cf965e15a053d968c94d"
	for _, tc := range []struct {
		name  string
		query Lookup
	}{
		{"en/lemma", Lookup{Lang: "en", Lemma: "bank"}},
		{"en/form", Lookup{Lang: "en", Lemma: "children"}},
		{"en/cue", Lookup{Lang: "en", Lemma: "bank", Cue: "river"}},
		{"ja/lemma", Lookup{Lang: "ja", Lemma: "起きる"}},
		{"ja/form", Lookup{Lang: "ja", Lemma: "食べた"}},
		{"ja/cue", Lookup{Lang: "ja", Lemma: "起きる", Cue: "事故"}},
		{"en/related", Lookup{Lang: "en", RelatedTo: "en-36f77333d5f302afb080a7df"}},
		{"ja/related", Lookup{Lang: "ja", RelatedTo: "ja-584bec9dd2bede2662b196d0"}},
		{"en/dense/first", Lookup{Lang: "en", RelatedTo: dense}},
		{"en/dense/next", Lookup{Lang: "en", RelatedTo: dense, Offset: 50}},
	} {
		b.Run(tc.name, func(b *testing.B) {
			ctx := b.Context()
			for b.Loop() {
				hits, err := Search(ctx, db, tc.query)
				if err != nil {
					b.Fatal(err)
				}
				if len(hits) == 0 || tc.query.Cue != "" && hits[0].CueScore == nil {
					b.Fatalf("missing search results for %+v", tc.query)
				}
			}
		})
	}
}
