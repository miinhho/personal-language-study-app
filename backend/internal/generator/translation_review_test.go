package generator

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
)

func TestSourceComparisonKeepsDraftAndEditorIndependent(t *testing.T) {
	ctx, lex := t.Context(), lexicon(t)
	p, err := ParseDraft(ctx, lex, draft, "en")
	if err != nil {
		t.Fatal(err)
	}
	p.Lines[0].Translation = "우리 버스야!"
	drafts := []wire.Practice{p}
	run := StockSource{Planned: true, Request: func(_ context.Context, prompt string) (string, error) {
		if strings.Contains(prompt, "Editorial data:") {
			if strings.Contains(prompt, "우리 버스야!") {
				t.Fatal("writer's translation disclosed to source reader")
			}
			return batchEditorAccept(t, draft), nil
		}
		if !strings.Contains(prompt, "우리 버스야!") || !strings.Contains(prompt, "우리 기차야!") || !strings.Contains(prompt, "상대방에게 물어") || strings.Contains(prompt, "기차 여행") {
			t.Fatal("expected both readings and intent without editorial framing")
		}
		if !strings.Contains(prompt, `"translation":"우리 기차야!"`) || !strings.Contains(prompt, `"alternativeOnly":"우리 버스야!"`) {
			t.Fatal("incorrect primary translation or missing writer alternative")
		}
		return approvalForPrompt(t, prompt, ""), nil
	}}.session(studyDB(t, filepath.Join(t.TempDir(), "study.db")), "en", "comparison")
	run.indexed = true
	edited, _, decisions, err := run.assess(ctx, lex, drafts, nil, true)
	if err != nil {
		t.Fatal(err)
	}
	if decisions[0] != "" || len(run.patches) != 0 || edited[0].Lines[0].Translation != "우리 기차야!" || drafts[0].Lines[0].Translation != "우리 버스야!" || edited[0].ID != p.ID {
		t.Fatal("expected the source reading without mutating the writer's draft")
	}
	edited[0].Lines[0].Uses[0].Meaning = "변경"
	if drafts[0].Lines[0].Uses[0].Meaning == "변경" {
		t.Fatal("annotation mutation leaked to draft")
	}
}

func TestIncompleteEditorReadingCannotLeakAcrossDrafts(t *testing.T) {
	ctx, lex := t.Context(), lexicon(t)
	p, err := ParseDraft(ctx, lex, draft, "en")
	if err != nil {
		t.Fatal(err)
	}
	p.Lines[0].Translation = "기차가 왔네!"
	drafts := []wire.Practice{p, p}
	raw := batchEditorAccept(t, draft, draft)
	last := strings.LastIndex(raw, "가자!")
	bad := raw[:last] + "Go!" + raw[last+len("가자!"):]
	if result, _, err := readEditorial(bad, drafts, make([]sourceReading, 2)); err == nil || result != nil {
		t.Fatal("incomplete editor reading allowed")
	}
	if drafts[0].Lines[0].Translation != "기차가 왔네!" || drafts[1].Lines[0].Translation != "기차가 왔네!" {
		t.Fatal("a rejected batch modified another draft")
	}
	rejected := `[{"index":0,"accepted":false,"reason":"역할이 불분명하다."}]`
	result, reasons, err := readEditorial(rejected, drafts[:1], make([]sourceReading, 1))
	if err != nil || reasons[0] == "" || result[0].Lines[0].Translation != "기차가 왔네!" {
		t.Fatal("expected unchanged rejected draft", err)
	}
	recheck, err := reviewPrompt(ctx, lex, drafts, true)
	if err != nil || !strings.Contains(recheck, koreanExchange) {
		t.Fatal("missing question and answer check on correction", err)
	}
	release, err := ReleasePrompt(drafts[:1])
	if err != nil || !strings.Contains(release, koreanExchange) {
		t.Fatal("missing question and answer check on release", err)
	}
}

func TestApprovalNeedsAlignedSourceEvidence(t *testing.T) {
	p, err := ParseDraft(t.Context(), lexicon(t), draft, "en")
	if err != nil {
		t.Fatal(err)
	}
	refs := make([]sourceReading, 2)
	drafts := []wire.Practice{p, p}
	accepted := batchEditorAccept(t, draft)
	for _, bad := range []string{strings.Replace(accepted, `"가자!",`, "", 1), strings.Replace(accepted, "가자!", "Let's go!", 1), strings.Replace(accepted, "가자!", "가자走!", 1)} {
		if _, _, err := readEditorial(bad, drafts[:1], refs[:1]); err == nil {
			t.Fatal("accepted an incomplete or untranslated source reading")
		}
	}
	raw := `[{"index":1,"accepted":false,"reason":"화자 오류"},` + accepted[1:]
	if _, _, err := readEditorial(raw, drafts, refs); err != nil || len(refs[1].Rendering) != 0 || refs[0].Rendering[0] != "우리 기차야!" {
		t.Fatal(refs, err)
	}
	const approval = `[{"index":1,"decision":"ok"},{"index":0,"decision":"ok"}]`
	if _, err := decodeReview(approval, 2, nil, drafts...); err == nil {
		t.Fatal("accepted a verdict without comparing the independent reading")
	}
	if _, err := CheckReview(approval, 2); err != nil {
		t.Fatal("legacy approvals must remain readable", err)
	}
	prompt, err := reviewWithReadings(t.Context(), lexicon(t), drafts, true, refs)
	if err != nil {
		t.Fatal(err)
	}
	good := approvalForPrompt(t, prompt, "")
	if _, err := decodeReview(good, 2, nil, drafts...); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{
		strings.Replace(good, "우리 기차야!", "우리가 탈 열차야!", 1),
		strings.Replace(good, `"match":true`, `"match":false`, 1),
		strings.Replace(good, `"senses":["문맥과 사전 의미 일치"]`, `"senses":[]`, 1),
		strings.Replace(good, `"inference":"화자가 확인한다."`, `"inference":""`, 1),
	} {
		if _, err := decodeReview(bad, 2, nil, drafts...); err == nil {
			t.Fatal("accepted paraphrased, incomplete or contradictory review", bad)
		}
	}
}

func approvalForPrompt(t *testing.T, prompt, rejectLast string) string {
	t.Helper()
	_, raw, _ := strings.Cut(prompt, "Review data: ")
	var input struct{ Drafts []wire.Practice }
	if err := json.Unmarshal([]byte(raw), &input); err != nil {
		t.Fatal(err)
	}
	reports := make([]map[string]any, len(input.Drafts))
	for i, d := range input.Drafts {
		var turns []turnComparisonEvidence
		var senses []string
		for _, line := range d.Lines {
			turns = append(turns, turnComparisonEvidence{Quote: line.Translation, Inference: "화자가 확인한다.", Match: true})
			for range line.Uses {
				senses = append(senses, "문맥과 사전 의미 일치")
			}
		}
		reports[i] = map[string]any{"index": i, "turns": turns, "senses": senses, "decision": "ok"}
		if rejectLast != "" && i == len(input.Drafts)-1 {
			reports[i]["decision"] = rejectLast
		}
	}
	data, err := json.Marshal(reports)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}
