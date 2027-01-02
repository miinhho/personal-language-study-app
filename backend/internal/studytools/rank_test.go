package studytools

import (
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"strings"
	"testing"

	"github.com/miinhho/personal-language-study-app/backend/internal/database"
	"github.com/miinhho/personal-language-study-app/backend/internal/lessontest"
	"github.com/x448/float16"
)

func TestCueLookup(t *testing.T) {
	ctx := t.Context()
	db := lessontest.NewLexicon(t, ":memory:")
	add := func(id, lang, lemma string, x, y float32) {
		t.Helper()
		if _, err := db.Exec("INSERT INTO senses VALUES(NULL,?,?,?,'definition','')", id, lang, lemma); err != nil {
			t.Fatal(err)
		}
		if x != 0 || y != 0 {
			v := make([]byte, 384*2)
			binary.LittleEndian.PutUint16(v, float16.Fromfloat32(x).Bits())
			binary.LittleEndian.PutUint16(v[len(v)-2:], float16.Fromfloat32(y).Bits())
			if _, err := db.Exec("INSERT INTO embeddings VALUES((SELECT id FROM senses WHERE public_id=?),?)", id, v); err != nil {
				t.Fatal(err)
			}
		}
	}
	for i := range 51 {
		add(fmt.Sprintf("a%02d", i), "en", "bank", 0, 0)
	}
	add("b", "en", "bank", -1, 0)
	add("c", "en", "bank", 0, 1)
	add("d", "en", "bank", 0, 1)
	add("money1", "en", "money", 0.8, -0.6)
	add("money2", "en", "money", 0.6, 0.8)
	add("foreign", "ja", "money", -1, 0)
	q := Lookup{Lang: "en", Lemma: "bank", Cue: "Money"}
	first, err := Search(ctx, db, q)
	if err != nil || len(first) != 50 || first[0].ID != "c" || first[1].ID != "d" || first[2].ID != "b" || first[3].ID != "a00" {
		t.Fatalf("rank all matches, retaining stable ties: %v %v", first, err)
	}
	// Binary16 rounded cue components, normalized before ranking.
	const x, y = 0.7998046875, 0.60009765625
	norm := math.Hypot(x, y)
	if first[0].CueScore == nil || math.Abs(*first[0].CueScore-x/norm) > 1e-6 ||
		first[2].CueScore == nil || *first[2].CueScore >= 0 || first[3].CueScore != nil {
		t.Fatal("expected best same-language scores, retaining missing vectors as unscored")
	}
	q.Offset = 50
	second, err := Search(ctx, db, q)
	if err != nil || len(second) != 4 || second[0].ID != "a47" {
		t.Fatalf("page two: %v %v", second, err)
	}
	q.Offset, q.Cue = 0, "money1"
	hits, err := Search(ctx, db, q)
	if err != nil || len(hits) == 0 || hits[0].CueScore == nil || math.Abs(*hits[0].CueScore+y/norm) > 1e-6 {
		t.Fatalf("sense ID cue: %v %v", hits, err)
	}
	q.Cue = "foreign"
	hits, err = Search(ctx, db, q)
	if err != nil || len(hits) == 0 || hits[0].ID != "a00" || hits[0].CueScore != nil {
		t.Fatalf("unknown cue fallback: %v %v", hits, err)
	}
	if _, err := Search(ctx, db, Lookup{Lang: "en", RelatedTo: "c", Cue: "money"}); err == nil {
		t.Fatal("mixed cue and relation search")
	}
	add("eat", "ja", "食べる", 1, 0)
	add("rice", "ja", "ご飯", 1, 0)
	hits, err = Search(ctx, db, Lookup{Lang: "ja", Lemma: "食へ\u3099る", Cue: "こ\u3099飯"})
	if err != nil || len(hits) != 1 || hits[0].ID != "eat" || hits[0].CueScore == nil || *hits[0].CueScore != 1 {
		t.Fatalf("decomposed kana in lookup and cue: %v %v", hits, err)
	}
	add("go", "en", "go", 0, 1)
	add("hurry", "ja", "急ぐ", 1, 0)
	if _, err := db.Exec("INSERT INTO forms VALUES('went','',(SELECT id FROM senses WHERE public_id='go'),0),('急いで','',(SELECT id FROM senses WHERE public_id='hurry'),0)"); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ lang, lemma, base, inflected string }{
		{"en", "bank", "go", "Went"},
		{"ja", "食べる", "急ぐ", "急いで"},
	} {
		base, err := Search(ctx, db, Lookup{Lang: tc.lang, Lemma: tc.lemma, Cue: tc.base})
		if err != nil || len(base) == 0 || base[0].CueScore == nil {
			t.Fatalf("canonical cue %q: %v %v", tc.base, base, err)
		}
		inflected, err := Search(ctx, db, Lookup{Lang: tc.lang, Lemma: tc.lemma, Cue: tc.inflected})
		if err != nil || len(inflected) != len(base) {
			t.Fatalf("inflected cue %q: %v %v", tc.inflected, inflected, err)
		}
		for i := range base {
			if base[i].ID != inflected[i].ID || (base[i].CueScore == nil) != (inflected[i].CueScore == nil) ||
				(base[i].CueScore != nil && *base[i].CueScore != *inflected[i].CueScore) {
				t.Fatalf("cue %q differs from %q at %d", tc.inflected, tc.base, i)
			}
		}
	}
	if _, err := db.Exec("UPDATE embeddings SET vector=zeroblob(768) WHERE sense=(SELECT id FROM senses WHERE public_id='b')"); err != nil {
		t.Fatal(err)
	}
	q.Cue = "money"
	if _, err := Search(ctx, db, q); err == nil {
		t.Fatal("accepted an unnormalized vector")
	}
}

func TestPipelineCueLookup(t *testing.T) {
	path := os.Getenv("STUDY_CUE_DB")
	if path == "" {
		t.Skip("set STUDY_CUE_DB to a dictionary with embeddings")
	}
	db, err := database.OpenLexicon(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, tc := range []struct{ lang, lemma, cue, want string }{
		{"en", "bank", "money", "deposits"},
		{"en", "bank", "river", "sloping land"},
		{"ja", "起きる", "寝る", "wake up"},
		{"ja", "起きる", "事故", "occur"},
		{"ja", "払う", "お金", "pay"},
		{"ja", "払う", "掃除", "dust off"},
	} {
		hits, err := Search(t.Context(), db, Lookup{Lang: tc.lang, Lemma: tc.lemma, Cue: tc.cue})
		if err != nil || len(hits) == 0 || hits[0].CueScore == nil || !strings.Contains(hits[0].Gloss, tc.want) {
			t.Errorf("expected %q with cue %q to select %q: %v %v", tc.lemma, tc.cue, tc.want, hits, err)
		}
	}
}
