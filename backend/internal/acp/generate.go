// Package acp requests a single practice from a locally configured Codex adapter.
package acp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/ironpark/acp-go/acp1"
)

// The client offers neither filesystem nor terminal services. An unattended
// generation run must never grant a privilege requested by the model.
type client struct{}

const model = "gpt-6-luna"

func option(id acp1.SessionConfigID, value acp1.SessionConfigValueID) acp1.InitialSessionConfigOption {
	return acp1.NewInitialSessionConfigOption(acp1.InitialSessionConfigOptionUntagged{ConfigID: id, Value: value})
}

func (client) RequestPermission(context.Context, *acp1.RequestPermissionRequest) (*acp1.RequestPermissionResponse, error) {
	return acp1.PermissionCancelled(), nil
}

func (client) SessionUpdate(context.Context, *acp1.SessionNotification) error {
	return nil // Generate consumes the active turn's ordered updates.
}

// adapterEnv keeps the runtime and login locations needed by the adapter.
// Other application credentials and arbitrary environment variables stay local.
func adapterEnv(environ []string) []string {
	allowed := map[string]bool{
		"PATH": true, "PATHEXT": true, "COMSPEC": true, "SYSTEMROOT": true, "WINDIR": true,
		"SYSTEMDRIVE": true, "OS": true, "TEMP": true, "TMP": true, "TMPDIR": true,
		"HOME": true, "USERPROFILE": true, "HOMEDRIVE": true, "HOMEPATH": true,
		"USER": true, "LOGNAME": true, "USERNAME": true, "USERDOMAIN": true,
		"APPDATA": true, "LOCALAPPDATA": true, "PROGRAMDATA": true,
		"PROGRAMFILES": true, "PROGRAMFILES(X86)": true, "PROGRAMW6432": true,
		"CODEX_PATH": true, "CODEX_HOME": true, "XDG_CONFIG_HOME": true,
		"XDG_DATA_HOME": true, "XDG_CACHE_HOME": true, "XDG_RUNTIME_DIR": true,
		"LANG": true, "LANGUAGE": true, "LC_ALL": true, "LC_CTYPE": true,
		"SSL_CERT_FILE": true, "SSL_CERT_DIR": true, "NODE_EXTRA_CA_CERTS": true,
	}
	env := make([]string, 0, len(environ))
	for _, entry := range environ {
		name, _, ok := strings.Cut(entry, "=")
		if ok && allowed[strings.ToUpper(name)] {
			env = append(env, entry)
		}
	}
	return env
}

// Generate launches a trusted adapter without invoking a shell. The caller must
// validate the resulting text against the practice contract before saving it.
func Generate(ctx context.Context, command []string, prompt, lexicon string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if len(command) == 0 || command[0] == "" || strings.TrimSpace(prompt) == "" || lexicon == "" {
		return "", errors.New("ACP requires an adapter command, prompt and lexicon")
	}
	executable, err := os.Executable()
	if err != nil {
		return "", err
	}
	path, err := filepath.Abs(lexicon)
	if err != nil {
		return "", err
	}
	dir, err := os.MkdirTemp("", "study-acp-*")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(dir)

	ctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	cmd := exec.Command(command[0], command[1:]...)
	cmd.Dir = dir
	cmd.Env = adapterEnv(cmd.Environ())
	agent, err := acp1.SpawnAgent(ctx, cmd, func(*acp1.ClientSideConnection) acp1.Client { return client{} })
	if err != nil {
		return "", fmt.Errorf("start ACP adapter: %w", err)
	}
	defer agent.Close()
	init, err := agent.Initialize(ctx, &acp1.InitializeRequest{})
	if err != nil {
		return "", fmt.Errorf("initialize ACP: %w", err)
	}
	if init.ProtocolVersion != acp1.ProtocolVersion {
		return "", fmt.Errorf("unsupported ACP version %d", init.ProtocolVersion)
	}
	session, err := agent.NewSession(ctx, &acp1.NewSessionRequest{
		Cwd: dir,
		ConfigOptions: []acp1.InitialSessionConfigOption{
			option("model", model), option("mode", "read-only"), option("reasoning_effort", "high"),
		},
		Meta: acp1.Meta{"codex": []byte(`{"ephemeral":true}`)},
		MCPServers: []acp1.MCPServer{acp1.NewMCPServer(acp1.MCPServerStdio{
			Name: "study", Command: executable, Args: []string{"tools", "-lexicon", path},
		})},
	})
	if err != nil {
		return "", fmt.Errorf("create ACP session (check adapter login): %w", err)
	}
	// A user-level default may select another model. Never send a prompt
	// until the adapter confirms the requested model and access mode.
	required := map[acp1.SessionConfigID]acp1.SessionConfigValueID{"model": model, "mode": "read-only"}
	for _, o := range session.ConfigOptions {
		if s, ok := o.Variant().(acp1.SessionConfigOptionSelect); ok {
			if want, needed := required[s.ID]; needed && s.CurrentValue == want {
				delete(required, s.ID)
			} else if s.ID == "model" || s.ID == "mode" {
				return "", fmt.Errorf("unexpected ACP option %s=%s", s.ID, s.CurrentValue)
			}
		}
	}
	if len(required) > 0 {
		return "", errors.New("ACP adapter did not confirm Luna in read-only mode")
	}
	slog.Info("ACP session verified", "model", model, "mode", "read-only")
	turn, err := agent.Session(session.SessionID).Prompt(ctx, acp1.TextBlock(prompt))
	if err != nil {
		return "", fmt.Errorf("send ACP prompt: %w", err)
	}
	// One turn may include progress messages before a dictionary tool call.
	// ACP associates chunks of the final answer with a distinct message ID.
	// Turn.Text concatenates every message, corrupting otherwise valid JSON.
	var answer strings.Builder
	var id string
	for update := range turn.Updates() {
		chunk, ok := update.As[acp1.SessionUpdateAgentMessageChunk]()
		if !ok {
			continue
		}
		next := ""
		if chunk.MessageID != nil {
			next = string(*chunk.MessageID)
		}
		if next != id {
			answer.Reset()
			id = next
		}
		if text, ok := acp1.TextOf(chunk.Content); ok {
			answer.WriteString(text)
		}
	}
	response, err := turn.Wait()
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	if err != nil {
		return "", fmt.Errorf("receive ACP response: %w", err)
	}
	if response.StopReason != acp1.StopReasonEndTurn {
		return "", fmt.Errorf("incomplete ACP answer: %s", response.StopReason)
	}
	return jsonAnswer(answer.String()), nil
}

// Codex ACP may concatenate a progress sentence and the final answer. Accept
// only a short plain-text preface. The caller still validates the entire suffix.
func jsonAnswer(answer string) string {
	answer = strings.TrimSpace(answer)
	i := strings.IndexAny(answer, "[{")
	if i > 0 && i <= 512 && !strings.ContainsAny(answer[:i], "\"]}`") && json.Valid([]byte(answer[i:])) {
		return answer[i:]
	}
	return answer
}
