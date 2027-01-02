// Package acp runs isolated Codex requests through a locally configured adapter.
package acp

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/ironpark/acp-go/acp1"
)

// Every Generate starts a new process and ephemeral workspace. ReviewInput
// contains only the draft context for this call's read-only review tool.
type Adapter struct {
	Command      []string
	Lexicon      string
	Model        string
	ReviewInput  []byte
	RequiredTool string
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
		"CODEX_HOME": true, "XDG_CONFIG_HOME": true,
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
func (a Adapter) Generate(ctx context.Context, prompt string) (string, error) {
	command, lexicon := a.Command, a.Lexicon
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if strings.TrimSpace(a.Model) == "" {
		return "", errors.New("ACP requires an explicit model")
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
	dir, err = filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	toolArgs := []string{"tools", "-lexicon", path}
	if len(a.ReviewInput) > 0 {
		input := filepath.Join(dir, "review.json")
		if err := os.WriteFile(input, a.ReviewInput, 0600); err != nil {
			return "", fmt.Errorf("prepare review input: %w", err)
		}
		toolArgs = append(toolArgs, "-review-input", input)
	}

	ctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	cmd := exec.Command(command[0], command[1:]...)
	cmd.Dir = dir
	cmd.Env = adapterEnv(cmd.Environ())
	agent, err := startAdapter(ctx, cmd)
	if err != nil {
		return "", fmt.Errorf("start ACP adapter: %w", err)
	}
	defer agent.Close()

	session, err := a.newSession(ctx, agent, dir, executable, toolArgs)
	if err != nil {
		return "", err
	}
	turn, err := session.Prompt(ctx, acp1.TextBlock(prompt))
	if err != nil {
		return "", fmt.Errorf("send ACP prompt: %w", err)
	}
	return readTurn(ctx, turn, a.RequiredTool)
}

func spawn(ctx context.Context, cmd *exec.Cmd) (*acp1.RemoteAgent, error) {
	return acp1.SpawnAgent(ctx, cmd, func(*acp1.ClientSideConnection) acp1.Client { return client{} })
}
