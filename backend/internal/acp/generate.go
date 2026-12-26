// Package acp requests a single practice from a locally configured Codex adapter.
package acp

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/ironpark/acp-go/acp1"
)

// The client offers neither filesystem nor terminal services. An unattended
// generation run must never grant a privilege requested by the model.
type client struct{}

func (client) RequestPermission(context.Context, *acp1.RequestPermissionRequest) (*acp1.RequestPermissionResponse, error) {
	return acp1.PermissionCancelled(), nil
}

func (client) SessionUpdate(context.Context, *acp1.SessionNotification) error {
	return nil // Turn.Text collects ordered message chunks for the active turn.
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
	// The adapter needs its own login, never the relay's credentials.
	cmd.Env = slices.DeleteFunc(cmd.Environ(), func(entry string) bool {
		name, _, _ := strings.Cut(entry, "=")
		return strings.EqualFold(name, "GOOGLE_APPLICATION_CREDENTIALS") ||
			strings.EqualFold(name, "FIREBASE_CONFIG")
	})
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
	session, err := agent.StartSession(ctx, &acp1.NewSessionRequest{
		Cwd:  dir,
		Meta: acp1.Meta{"codex": []byte(`{"ephemeral":true}`)},
		MCPServers: []acp1.MCPServer{acp1.NewMCPServer(acp1.MCPServerStdio{
			Name: "study", Command: executable, Args: []string{"tools", "-lexicon", path},
		})},
	})
	if err != nil {
		return "", fmt.Errorf("create ACP session (check adapter login): %w", err)
	}
	if _, err := agent.SetSessionMode(ctx, &acp1.SetSessionModeRequest{
		SessionID: session.ID, ModeID: "read-only",
	}); err != nil {
		return "", fmt.Errorf("select read-only Codex mode: %w", err)
	}
	turn, err := session.Prompt(ctx, acp1.TextBlock(prompt))
	if err != nil {
		return "", fmt.Errorf("send ACP prompt: %w", err)
	}
	answer, response, err := turn.Text()
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	if err != nil {
		return "", fmt.Errorf("receive ACP response: %w", err)
	}
	if response.StopReason != acp1.StopReasonEndTurn {
		return "", fmt.Errorf("incomplete ACP answer: %s", response.StopReason)
	}
	return strings.TrimSpace(answer), nil
}
