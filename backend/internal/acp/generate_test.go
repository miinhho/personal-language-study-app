package acp

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

const reviewFixture = `{"lang":"ja","draft":{"title":"약속 잡기"}}`

// The helper speaks raw JSON-RPC on the test binary's stdio. Check what the
// agent actually receives, independently of the SDK's Go types.
func TestAgentProcess(t *testing.T) {
	separator := slices.Index(os.Args, "--")
	if separator < 0 || len(os.Args) != separator+3 {
		return
	}
	mode, path := os.Args[separator+1], os.Args[separator+2]
	for _, key := range []string{"GOOGLE_APPLICATION_CREDENTIALS", "AWS_SECRET_ACCESS_KEY", "OPENAI_API_KEY", "CODEX_PATH"} {
		if os.Getenv(key) != "" {
			t.Fatalf("received %s", key)
		}
	}
	if os.Getenv("CODEX_HOME") != "test-codex-home" {
		t.Fatal("missing Codex home")
	}
	in := bufio.NewReader(os.Stdin)
	// The SDK writes the JSON and its newline separately. Read whole frames
	// and keep the adapter alive until the client closes its side of stdio.
	shutdown := func() {
		_, _ = io.Copy(io.Discard, in)
		os.Exit(0)
	}
	for _, method := range []string{"initialize", "session/new", "session/prompt"} {
		var req struct {
			ID     json.RawMessage
			Method string
			Params struct {
				ProtocolVersion int
				Cwd, SessionID  string
				ConfigOptions   []struct{ ConfigID, Value string }
				MCPServers      []struct {
					Name, Command string
					Args, Env     []string
				}
				Prompt []struct{ Type, Text string }
			}
		}
		frame, err := in.ReadBytes('\n')
		if err != nil {
			t.Fatalf("reading %s: %v", method, err)
		}
		if err := json.Unmarshal(frame, &req); err != nil || req.Method != method {
			t.Fatalf("expected %s, got %s (%v)", method, req.Method, err)
		}
		p := req.Params
		result := "{}"
		switch method {
		case "initialize":
			if p.ProtocolVersion != 1 {
				t.Fatal("unexpected ACP version")
			}
			result = `{"protocolVersion":1,"agentCapabilities":{},"authMethods":[]}`
		case "session/new":
			if !filepath.IsAbs(p.Cwd) || len(p.MCPServers) != 1 {
				t.Fatal("missing workspace or MCP server")
			}
			s := p.MCPServers[0]
			wantArgs := []string{"tools", "-lexicon", path}
			if mode == "end_turn" || mode == "denied" {
				input := filepath.Join(p.Cwd, "review.json")
				wantArgs = append(wantArgs, "-review-input", input)
				data, err := os.ReadFile(input)
				if err != nil || string(data) != reviewFixture {
					t.Fatalf("incorrect review input: %v", err)
				}
				if err := os.WriteFile(path+".cwd", []byte(p.Cwd), 0600); err != nil {
					t.Fatal(err)
				}
			}
			if s.Name != "study" || !filepath.IsAbs(s.Command) || s.Env == nil ||
				!slices.Equal(s.Args, wantArgs) {
				t.Fatalf("unexpected MCP config: %+v", s)
			}
			requested := make(map[string]string)
			for _, o := range p.ConfigOptions {
				requested[o.ConfigID] = o.Value
			}
			if requested["model"] != "test-model" || requested["mode"] != "read-only" {
				t.Fatal("missing model or sandbox selection")
			}
			result = `{"sessionId":"test","configOptions":[{"type":"select","id":"model","name":"Model","currentValue":"test-model","options":[]},{"type":"select","id":"mode","name":"Mode","currentValue":"read-only","options":[]}]}`
			switch mode {
			case "denied":
				result = strings.Replace(result, "read-only", "agent", 1)
			case "fallback":
				result = strings.Replace(result, "test-model", "unrequested", 1)
			case "missing":
				result = `{"sessionId":"test"}`
			}
		case "session/prompt":
			if p.SessionID != "test" || len(p.Prompt) != 1 || p.Prompt[0].Type != "text" || p.Prompt[0].Text != "일상" {
				t.Fatal("unexpected prompt")
			}
			if mode == "hang" {
				time.Sleep(time.Minute)
			}
			switch mode {
			case "failed", "failed_update", "invalid_review", "mcp_error", "unrelated":
				status := "in_progress"
				if mode == "failed" {
					status = "failed"
				}
				fmt.Printf(`{"jsonrpc":"2.0","method":"session/update","params":{"sessionId":"test","update":{"sessionUpdate":"tool_call","toolCallId":"1","title":"study: check_review","status":%q,"rawInput":{"server":"study","tool":"check_review"}}}}`+"\n", status)
				if mode == "failed" {
					shutdown()
				}
				status = "completed"
				if mode == "failed_update" {
					status = "failed"
				}
				id := "1"
				if mode == "unrelated" {
					id = "2"
				}
				fmt.Printf(`{"jsonrpc":"2.0","method":"session/update","params":{"sessionId":"test","update":{"sessionUpdate":"tool_call_update","toolCallId":%q,"status":%q,"rawOutput":{"result":{"isError":%t,"structuredContent":{"valid":false}}}}}}`+"\n", id, status, mode == "mcp_error")
				fallthrough
			case "messages", "no_tool":
				for _, part := range []struct{ id, text string }{{"progress", "사전에서 `mention`을 조회할게요."}, {"final", "[{"}, {"final", "}]"}} {
					fmt.Printf(`{"jsonrpc":"2.0","method":"session/update","params":{"sessionId":"test","update":{"sessionUpdate":"agent_message_chunk","messageId":%q,"content":{"type":"text","text":%q}}}}`+"\n", part.id, part.text)
				}
				result = `{"stopReason":"end_turn"}`
			default:
				for _, chunk := range []struct{ kind, text string }{
					{"agent_thought_chunk", "ignore"}, {"agent_message_chunk", "急い"}, {"agent_message_chunk", "で"},
				} {
					fmt.Printf(`{"jsonrpc":"2.0","method":"session/update","params":{"sessionId":"test","update":{"sessionUpdate":%q,"content":{"type":"text","text":%q}}}}`+"\n", chunk.kind, chunk.text)
				}
				result = fmt.Sprintf(`{"stopReason":%q}`, mode)
			}
		}
		fmt.Printf(`{"jsonrpc":"2.0","id":%s,"result":%s}`+"\n", req.ID, result)
	}
	shutdown()
}

func TestGenerateRequiresModelBeforeLaunch(t *testing.T) {
	a := Adapter{Command: []string{filepath.Join(t.TempDir(), "missing")}, Lexicon: "lexicon.sqlite"}
	if _, err := a.Generate(t.Context(), "일상"); err == nil || !strings.Contains(err.Error(), "explicit model") {
		t.Fatalf("expected model configuration error before process launch, got %v", err)
	}
}

func TestGenerate(t *testing.T) {
	t.Setenv("GOOGLE_APPLICATION_CREDENTIALS", "private-test-value")
	t.Setenv("AWS_SECRET_ACCESS_KEY", "private-test-value")
	t.Setenv("OPENAI_API_KEY", "private-test-value")
	t.Setenv("CODEX_PATH", "stale-store-codex")
	t.Setenv("CODEX_HOME", "test-codex-home")
	for _, mode := range []string{"end_turn", "messages", "max_tokens", "denied", "fallback", "missing", "hang", "failed", "failed_update", "invalid_review", "no_tool", "unrelated", "mcp_error"} {
		t.Run(mode, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "개인 사전.sqlite")
			cmd := []string{os.Args[0], "-test.run=^TestAgentProcess$", "--", mode, path}
			timeout := 10 * time.Second
			if mode == "hang" {
				timeout = time.Second
			}
			ctx, cancel := context.WithTimeout(t.Context(), timeout)
			defer cancel()
			adapter := Adapter{Command: cmd, Lexicon: path, Model: "test-model"}
			if mode == "end_turn" || mode == "denied" {
				adapter.ReviewInput = []byte(reviewFixture)
			}
			if mode == "invalid_review" || mode == "no_tool" || mode == "unrelated" || mode == "mcp_error" {
				adapter.RequiredTool = "check_review"
			}
			got, err := adapter.Generate(ctx, "일상")
			if len(adapter.ReviewInput) > 0 {
				dir, readErr := os.ReadFile(path + ".cwd")
				if readErr != nil {
					t.Fatal(readErr)
				}
				if _, statErr := os.Stat(string(dir)); !errors.Is(statErr, os.ErrNotExist) {
					t.Fatalf("review workspace left behind after %s: %s (%v)", mode, dir, statErr)
				}
			}
			switch mode {
			case "failed", "failed_update", "no_tool", "unrelated", "mcp_error":
				if got != "" || !errors.Is(err, ErrToolFailed) {
					t.Fatalf("accepted tool failure: %q %v", got, err)
				}
				return
			case "messages", "invalid_review":
				if err != nil || got != "[{}]" {
					t.Fatalf("message boundaries lost: %q: %v", got, err)
				}
				return
			}
			if mode == "end_turn" {
				if got != "急いで" || err != nil {
					t.Fatalf("answer %q, error %v", got, err)
				}
				return
			}
			if got != "" || err == nil {
				t.Fatalf("accepted partial answer %q, error %v", got, err)
			}
			switch mode {
			case "hang":
				if !errors.Is(err, context.DeadlineExceeded) {
					t.Fatal(err)
				}
			case "max_tokens":
				if !strings.Contains(err.Error(), "max_tokens") {
					t.Fatal(err)
				}
			case "denied", "fallback", "missing":
				if !strings.Contains(err.Error(), "unexpected ACP option") && !strings.Contains(err.Error(), "did not confirm") {
					t.Fatal(err)
				}
			}
		})
	}
}

func TestJSONAnswer(t *testing.T) {
	if got := jsonAnswer("표현을 확인하겠습니다.[{}]"); got != "[{}]" {
		t.Fatal(got)
	}
	for _, raw := range []string{"{}[]", "note [invalid] []", "note [", "note [] more", "note {oops}"} {
		if jsonAnswer(raw) != raw {
			t.Fatalf("altered malformed response %q", raw)
		}
	}
}
