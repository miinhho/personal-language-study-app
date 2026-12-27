package importer

import (
	"bytes"
	"database/sql"
	"encoding/json/v2"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf16"

	"github.com/miinhho/personal-language-study-app/backend/internal/database"
	"github.com/miinhho/personal-language-study-app/backend/internal/learner"
	"github.com/miinhho/personal-language-study-app/backend/internal/lessontest"
	"github.com/miinhho/personal-language-study-app/backend/internal/publication"
	"github.com/miinhho/personal-language-study-app/backend/internal/studytools"
	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
)

// These authored turns simulate model output, not a fluency benchmark. Resolve
// sense IDs at run time so no dictionary export is needed in the repository.
type bulkTurn struct{ en, ja, reading, ko string }
type bulkExpression struct{ lemma, surface, clue, meaning string }
type bulkScene struct {
	category, title string
	en, ja          bulkExpression
	turns           [4]bulkTurn
}

var bulkScenes = []bulkScene{
	{"일상", "늦잠 잔 아침",
		bulkExpression{"wake up", "wake up", "stop sleeping", "잠에서 깨다"},
		bulkExpression{"起きる", "起きた", "wake up", "잠에서 깨다"},
		[4]bulkTurn{
			{"What time did you wake up on @?", "@は何時に起きたの？", "@はなんじにおきたの？", "@에 몇 시에 일어났어?"},
			{"Around nine.", "九時くらい。", "くじくらい。", "아홉 시쯤."},
			{"Did you miss the bus?", "バスに乗り遅れた？", "ばすにのりおくれた？", "버스 놓쳤어?"},
			{"I just made it.", "ぎりぎり間に合ったよ。", "ぎりぎりまにあったよ。", "간신히 탔어."},
		}},
	{"일상", "빨래 나눠 하기",
		bulkExpression{"laundry", "laundry", "garments", "빨랫감"},
		bulkExpression{"洗濯", "洗濯", "washing", "빨래"},
		[4]bulkTurn{
			{"Can you do the laundry on @?", "@に洗濯してくれる？", "@にせんたくしてくれる？", "@에 빨래해 줄래?"},
			{"Sure, in the morning.", "うん、朝にね。", "うん、あさにね。", "응, 아침에 할게."},
			{"I'll hang it up.", "干すのは私がやるよ。", "ほすのはわたしがやるよ。", "너는 건 내가 할게."},
			{"Thanks for helping.", "助かるよ。", "たすかるよ。", "도와줘서 고마워."},
		}},
	{"여행·이동", "기차로 출근하기",
		bulkExpression{"train", "train", "railway cars", "기차"},
		bulkExpression{"電車", "電車", "electric train", "전철"},
		[4]bulkTurn{
			{"🚆 Which train are you taking on @?", "🚆 @はどの電車に乗る？", "@はどのでんしゃにのる？", "@엔 어떤 열차를 탈 거야?"},
			{"The eight o'clock express.", "八時の急行。", "はちじのきゅうこう。", "여덟 시 급행."},
			{"Does it stop here?", "ここに止まる？", "ここにとまる？", "여기에 서?"},
			{"Yes, on platform two.", "うん、二番線だよ。", "うん、にばんせんだよ。", "응, 2번 승강장이야."},
		}},
	{"여행·이동", "승차권 날짜 확인",
		bulkExpression{"ticket", "ticket", "commercial document", "승차권"},
		bulkExpression{"切符", "切符", "travel", "승차권"},
		[4]bulkTurn{
			{"Is this ticket valid on @?", "この切符は@に使えますか？", "このきっぷは@につかえますか？", "이 표를 @에 쓸 수 있나요?"},
			{"Yes, all day.", "はい、一日中使えます。", "はい、いちにちじゅうつかえます。", "네, 하루 종일 쓸 수 있습니다."},
			{"Even on the express?", "急行でも？", "きゅうこうでも？", "급행도요?"},
			{"Local trains only.", "普通列車だけです。", "ふつうれっしゃだけです。", "일반 열차만 됩니다."},
		}},
	{"카페·식당", "카페에서 만나기",
		bulkExpression{"coffee", "coffee", "beverage", "커피"},
		bulkExpression{"コーヒー", "コーヒー", "coffee", "커피"},
		[4]bulkTurn{
			{"Want to grab coffee on @?", "@にコーヒーでも飲まない？", "@にこーひーでものまない？", "@에 커피 한잔할래?"},
			{"How about after lunch?", "お昼の後は？", "おひるのあとは？", "점심 먹고 어때?"},
			{"At the usual place?", "いつもの店で？", "いつものみせで？", "늘 가던 곳에서?"},
			{"See you there.", "そこで会おう。", "そこであおう。", "거기서 보자."},
		}},
	{"카페·식당", "저녁 예약",
		bulkExpression{"reservation", "reservation", "act of reserving", "예약"},
		bulkExpression{"予約", "予約", "booking", "예약"},
		[4]bulkTurn{
			{"Can I make a reservation for @?", "@の予約はできますか？", "@のよやくはできますか？", "@ 예약 가능한가요?"},
			{"For how many people?", "何名様ですか？", "なんめいさまですか？", "몇 분이세요?"},
			{"Two, at six.", "六時に二人です。", "ろくじにふたりです。", "여섯 시에 두 명입니다."},
			{"We have a table by the window.", "窓側のお席が空いています。", "まどがわのおせきがあいています。", "창가 자리가 비어 있어요."},
		}},
	{"친구·관계", "약속 장소 정하기",
		bulkExpression{"meet", "meet", "socially", "만나다"},
		bulkExpression{"会う", "会おう", "to meet", "만나다"},
		[4]bulkTurn{
			{"Let's meet on @.", "@に会おうよ。", "@にあおうよ。", "@에 만나자."},
			{"Where?", "どこで？", "どこで？", "어디에서?"},
			{"How about the library?", "図書館はどう？", "としょかんはどう？", "도서관 어때?"},
			{"I'll wait outside.", "外で待ってるね。", "そとでまってるね。", "밖에서 기다릴게."},
		}},
	{"친구·관계", "영화 약속",
		bulkExpression{"movie", "movie", "entertainment", "영화"},
		bulkExpression{"映画", "映画", "film", "영화"},
		[4]bulkTurn{
			{"🎬 Are you free for a movie on @?", "🎬 @に映画を見に行ける？", "@にえいがをみにいける？", "@에 영화 보러 갈 수 있어?"},
			{"Only in the evening.", "夜なら行けるよ。", "よるならいけるよ。", "저녁이면 갈 수 있어."},
			{"There's a comedy at seven.", "七時にコメディーがあるよ。", "しちじにこめでぃーがあるよ。", "일곱 시에 코미디 영화가 있어."},
			{"Sounds good.", "いいね。", "いいね。", "좋다."},
		}},
	{"업무", "회의 시간 확인",
		bulkExpression{"meeting", "meeting", "formally", "회의"},
		bulkExpression{"会議", "会議", "conference", "회의"},
		[4]bulkTurn{
			{"What time is the meeting on @?", "@の会議は何時ですか？", "@のかいぎはなんじですか？", "@ 회의가 몇 시죠?"},
			{"It starts at ten.", "十時からです。", "じゅうじからです。", "열 시에 시작합니다."},
			{"Can I join online?", "オンラインでも参加できますか？", "おんらいんでもさんかできますか？", "온라인으로 참석해도 될까요?"},
			{"I'll send you the link.", "リンクを送りますね。", "りんくをおくりますね。", "링크를 보내 드릴게요."},
		}},
	{"업무", "발표 연기 요청",
		bulkExpression{"put off", "put off", "later time", "미루다"},
		bulkExpression{"延期", "延期", "postponement", "연기"},
		[4]bulkTurn{
			{"Could we put off the presentation until @?", "発表を@まで延期できますか？", "はっぴょうを@までえんきできますか？", "발표를 @까지 미룰 수 있을까요?"},
			{"What's the issue?", "何か問題がありますか？", "なにかもんだいがありますか？", "무슨 문제가 있나요?"},
			{"We're still waiting for the numbers.", "まだ数字が出ていません。", "まだすうじがでていません。", "아직 수치가 안 나왔어요."},
			{"I'll check the schedule.", "予定を確認します。", "よていをかくにんします。", "일정을 확인할게요."},
		}},
	{"쇼핑", "영수증으로 환불받기",
		bulkExpression{"receipt", "receipt", "payment", "영수증"},
		bulkExpression{"レシート", "レシート", "receipt", "영수증"},
		[4]bulkTurn{
			{"Do you have the receipt from @?", "@のレシートはありますか？", "@のれしーとはありますか？", "@ 영수증이 있나요?"},
			{"Here it is.", "これです。", "これです。", "여기 있어요."},
			{"Would you like a refund?", "返金をご希望ですか？", "へんきんをごきぼうですか？", "환불을 원하세요?"},
			{"Yes, please.", "はい、お願いします。", "はい、おねがいします。", "네, 부탁합니다."},
		}},
	{"쇼핑", "재킷 교환",
		bulkExpression{"jacket", "jacket", "short coat", "재킷"},
		bulkExpression{"ジャケット", "ジャケット", "jacket", "재킷"},
		[4]bulkTurn{
			{"Can I exchange the jacket I bought on @?", "@に買ったジャケットを交換できますか？", "@にかったじゃけっとをこうかんできますか？", "@에 산 재킷을 교환할 수 있나요?"},
			{"Is it too big?", "大きすぎますか？", "おおきすぎますか？", "너무 큰가요?"},
			{"The sleeves are too long.", "袖が長すぎるんです。", "そでがながすぎるんです。", "소매가 너무 길어서요."},
			{"Please try this one.", "こちらをお試しください。", "こちらをおためしください。", "이걸 입어 보세요."},
		}},
}

var bulkDays = []bulkTurn{
	{"Monday", "月曜日", "げつようび", "월요일"},
	{"Tuesday", "火曜日", "かようび", "화요일"},
	{"Wednesday", "水曜日", "すいようび", "수요일"},
	{"Thursday", "木曜日", "もくようび", "목요일"},
	{"Friday", "金曜日", "きんようび", "금요일"},
	{"Saturday", "土曜日", "どようび", "토요일"},
}

func (s bulkScene) practice(t *testing.T, lex *sql.DB, day bulkTurn, lang string) wire.Practice {
	t.Helper()
	p := wire.Practice{Lang: lang, Category: s.category, Title: day.ko + " " + s.title, Situation: s.title, Tags: []string{day.ko}}
	for i, turn := range s.turns {
		line := wire.Line{Mine: i%2 == 1, Translation: strings.ReplaceAll(turn.ko, "@", day.ko), Uses: []wire.Usage{}}
		if lang == "en" {
			line.Text = strings.ReplaceAll(turn.en, "@", day.en)
		} else {
			line.Text = strings.ReplaceAll(turn.ja, "@", day.ja)
			line.Reading = strings.ReplaceAll(turn.reading, "@", day.reading)
		}
		p.Lines = append(p.Lines, line)
	}
	expr := s.en
	if lang == "ja" {
		expr = s.ja
	}
	senses, err := studytools.Search(t.Context(), lex, studytools.Lookup{Lang: lang, Lemma: expr.lemma})
	if err != nil {
		t.Fatal(err)
	}
	var id string
	for _, sense := range senses {
		if sense.Lemma == expr.lemma && strings.Contains(sense.Gloss, expr.clue) {
			if sense.Gloss == expr.clue {
				id = sense.ID
				break
			}
			id = sense.ID
		}
	}
	first := &p.Lines[0]
	prefix, _, found := strings.Cut(first.Text, expr.surface)
	if !found || id == "" {
		t.Fatalf("missing surface or sense for %q in %q", expr.surface, first.Text)
	}
	start := len(utf16.Encode([]rune(prefix)))
	first.Uses = []wire.Usage{{
		Start: start, End: start + len(utf16.Encode([]rune(expr.surface))),
		Surface: expr.surface, Lemma: expr.lemma, Sense: id, Meaning: expr.meaning,
	}}
	return p
}

// STUDY_BULK_TEST=1 regenerates the private JSONL fixture used by Android.
// Exercise both model validation and file import without calling an ACP adapter.
func TestBulkPractices(t *testing.T) {
	if os.Getenv("STUDY_BULK_TEST") != "1" {
		t.Skip("requires the local lexicon and writes data/bulk45.jsonl")
	}
	ctx := t.Context()
	lex := lessontest.LocalLexicon(t)
	db, err := database.Open(ctx, filepath.Join(t.TempDir(), "bulk.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	encode := func(p wire.Practice) []byte {
		t.Helper()
		raw, err := json.Marshal(p)
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	start := time.Now()
	var output bytes.Buffer
	count := 0
	for _, day := range bulkDays {
		for _, scene := range bulkScenes {
			for _, lang := range []string{"en", "ja"} {
				draft := scene.practice(t, lex, day, lang)
				p, err := Parse(ctx, lex, bytes.NewReader(encode(draft)), lang)
				if err != nil {
					t.Fatalf("validate %s %s: %v", lang, draft.Title, err)
				}
				count++
				// Stable export order, IDs and dates allow replay across invocations.
				p.ID = fmt.Sprintf("bulk-%03d-%s", count, lang)
				p.CreatedAt = 1767225600000 + int64(count)
				raw := encode(p)
				imported, err := Parse(ctx, lex, bytes.NewReader(raw), "")
				if err != nil {
					t.Fatal(err)
				}
				if err := publication.Save(ctx, db, imported); err != nil {
					t.Fatal(err)
				}
				if err := publication.Save(ctx, db, imported); err == nil {
					t.Fatal("duplicate ID accepted", p.ID)
				}
				imported.ID += "-copy"
				if err := publication.Save(ctx, db, imported); err == nil {
					t.Fatal("duplicate dialogue accepted", p.ID)
				}
				if strings.HasPrefix(p.Lines[0].Text, "🚆") {
					// Simulate a producer counting Unicode code points instead of UTF-16.
					u := &draft.Lines[0].Uses[0]
					u.Start--
					u.End--
					if _, err := Parse(ctx, lex, bytes.NewReader(encode(draft)), lang); err == nil {
						t.Fatalf("accepted a shifted range in %s", p.ID)
					}
				}
				var stored []byte
				if err := db.QueryRowContext(ctx, "SELECT payload FROM outbox WHERE id=? AND acked_at IS NULL", p.ID).Scan(&stored); err != nil {
					t.Fatal(err)
				}
				if !bytes.Equal(stored, raw) {
					t.Fatalf("outbox changed %s", p.ID)
				}
				output.Write(stored)
				output.WriteByte('\n')
			}
		}
	}
	for _, lang := range []string{"en", "ja"} {
		if n, err := learner.Unread(ctx, db, lang); err != nil || n != len(bulkScenes)*len(bulkDays) {
			t.Fatalf("%s stock=%d: %v", lang, n, err)
		}
	}
	t.Logf("validated, imported and replayed %d practices in %v", count, time.Since(start))
	const dir = "../../../data"
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	path := os.Getenv("STUDY_BULK_OUTPUT")
	if path == "" {
		path = filepath.Join(dir, "bulk45.jsonl")
	}
	// Keep an existing private fixture intact, even if it differs from this run.
	if previous, err := os.ReadFile(path); err == nil {
		if !bytes.Equal(previous, output.Bytes()) {
			t.Fatalf("%s already exists with different content; preserve it and move it before regenerating", path)
		}
		return
	} else if !os.IsNotExist(err) {
		t.Fatal(err)
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		t.Fatal(err)
	}
	_, writeErr := f.Write(output.Bytes())
	closeErr := f.Close()
	if writeErr != nil || closeErr != nil {
		t.Fatalf("write %s: %v; close: %v", path, writeErr, closeErr)
	}
}
