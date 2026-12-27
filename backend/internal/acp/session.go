package acp

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/ironpark/acp-go/acp1"
)

// The client offers neither filesystem nor terminal services. An unattended
// generation run must never grant a privilege requested by the model.
type client struct{}

func option(id acp1.SessionConfigID, value acp1.SessionConfigValueID) acp1.InitialSessionConfigOption {
	return acp1.NewInitialSessionConfigOption(acp1.InitialSessionConfigOptionUntagged{ConfigID: id, Value: value})
}

func (client) RequestPermission(context.Context, *acp1.RequestPermissionRequest) (*acp1.RequestPermissionResponse, error) {
	return acp1.PermissionCancelled(), nil
}

func (client) SessionUpdate(context.Context, *acp1.SessionNotification) error {
	return nil // Generate consumes the active turn's ordered updates.
}

func (a Adapter) newSession(ctx context.Context, agent *acp1.RemoteAgent, dir, executable, path string) (*acp1.ClientSession, error) {
	init, err := agent.Initialize(ctx, &acp1.InitializeRequest{})
	if err != nil {
		return nil, fmt.Errorf("initialize ACP: %w", err)
	}
	if init.ProtocolVersion != acp1.ProtocolVersion {
		return nil, fmt.Errorf("unsupported ACP version %d", init.ProtocolVersion)
	}
	model := acp1.SessionConfigValueID(a.Model)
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
		return nil, fmt.Errorf("create ACP session (check adapter login): %w", err)
	}
	// A user-level default may select another model. Never send a prompt
	// until the adapter confirms the requested model and access mode.
	required := map[acp1.SessionConfigID]acp1.SessionConfigValueID{"model": model, "mode": "read-only"}
	for _, o := range session.ConfigOptions {
		if s, ok := o.Variant().(acp1.SessionConfigOptionSelect); ok {
			if want, needed := required[s.ID]; needed && s.CurrentValue == want {
				delete(required, s.ID)
			} else if s.ID == "model" || s.ID == "mode" {
				return nil, fmt.Errorf("unexpected ACP option %s=%s", s.ID, s.CurrentValue)
			}
		}
	}
	if len(required) > 0 {
		return nil, errors.New("ACP adapter did not confirm the requested model and read-only mode")
	}
	slog.Info("ACP session verified", "model", model, "mode", "read-only")
	return agent.Session(session.SessionID), nil
}
