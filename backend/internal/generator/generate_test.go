package generator

import (
	"context"
	"database/sql"
	"path/filepath"
	"strings"
	"testing"

	"github.com/miinhho/personal-language-study-app/backend/internal/database"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const draft = `{"lang":"en","title":"기차 여행","category":"여행·이동","situation":"기차를 기다리며","lines":[
    {"text":"Our train!","translation":"우리 기차야!","mine":false,"uses":[{"start":4,"end":9,"surface":"train","lemma":"train","sense":"rail","meaning":"기차"}]},
    {"text":"Let's go!","translation":"가자!","mine":true,"uses":[]}]}`

func lexicon(t *testing.T) *sql.DB {
	t.Helper()
	path := filepath.Join(t.TempDir(), "사전 #1.db")
	db, err := sql.Open("sqlite3", path)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`CREATE TABLE senses(id,lang,lemma,gloss,reading);
    CREATE TABLE forms(lemma,sense);
    CREATE TABLE relations(source,target,kind,score);
    INSERT INTO senses VALUES('rail','en','train','railway cars',''),('teach','en','train','teach skills',''),('tram','en','tram','streetcar','');
    INSERT INTO relations VALUES('rail','tram','similar',0.91);`)
	if err != nil {
		t.Fatal(err)
	}
	if err = db.Close(); err != nil {
		t.Fatal(err)
	}
	db, err = database.OpenLexicon(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func TestLookupTools(t *testing.T) {
	ctx := t.Context()
	lex := lexicon(t)
	if _, err := lex.Exec("DELETE FROM senses"); err == nil {
		t.Fatal("writable lexicon")
	}
	in, out := mcp.NewInMemoryTransports()
	srv, err := toolServer(lex).Connect(ctx, in, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	c, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil).Connect(ctx, out, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	for _, test := range []struct {
		name string
		args any
		want string
	}{
		{"lookup", Lookup{Lang: "en", Lemma: "train"}, "teach"},
		{"lookup", Lookup{Lang: "en", RelatedTo: "rail"}, "streetcar"},
		{"situations", struct{}{}, "여행·이동"},
	} {
		res, err := c.CallTool(ctx, &mcp.CallToolParams{Name: test.name, Arguments: test.args})
		if err != nil {
			t.Fatal(err)
		}
		if res.IsError || len(res.Content) == 0 || !strings.Contains(res.Content[0].(*mcp.TextContent).Text, test.want) {
			t.Fatalf("tool %s: %#v", test.name, res)
		}
	}
}

func TestValidationAndStock(t *testing.T) {
	ctx := t.Context()
	lex := lexicon(t)
	for _, bad := range []string{
		draft + "{}", strings.Replace(draft, "rail", "fake", 1), strings.Replace(draft, "rail", "tram", 1),
		strings.Replace(draft, "가자!", "go!", 1), strings.Replace(draft, "우리 기차야!", "", 1),
	} {
		if _, err := Parse(ctx, lex, []byte(bad), "en"); err == nil {
			t.Fatal("accepted", bad)
		}
	}
	db, err := database.Open(ctx, filepath.Join(t.TempDir(), "study.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	calls := 0
	for range 2 {
		err = Refill(ctx, db, lex, "en", 1, func(context.Context, string) (string, error) { calls++; return draft, nil })
		if err != nil {
			t.Fatal(err)
		}
	}
	if calls != 1 {
		t.Fatalf("requested %d generations", calls)
	}
	_, err = db.Exec(`INSERT INTO events SELECT 'collect',json_object('kind','collect','lang','en','practiceId',id,'wordId','w','at',1,'source',json('{"usage":{"sense":"rail"}}')),1 FROM practices;
    INSERT INTO events VALUES ('grade','{"kind":"grade","lang":"en","wordId":"w","at":3,"rating":4,"memory":{"due":100}}',3),
    ('late','{"kind":"grade","lang":"en","wordId":"w","at":2,"rating":1,"memory":{"due":2}}',4);`)
	if err != nil {
		t.Fatal(err)
	}
	for _, now := range []int64{4, 100} {
		p, err := buildPrompt(ctx, db, "en", now)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(p, "rail") != (now >= 100) || !strings.Contains(p, "여행·이동") {
			t.Fatal(p)
		}
	}
}
