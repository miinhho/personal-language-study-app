//go:build !windows

package acp

import (
	"context"
	"os/exec"

	"github.com/ironpark/acp-go/acp1"
)

func startAdapter(ctx context.Context, cmd *exec.Cmd) (*acp1.RemoteAgent, error) {
	return spawn(ctx, cmd)
}
