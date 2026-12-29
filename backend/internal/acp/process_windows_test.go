package acp

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

func treeCommand(role, ready string) *exec.Cmd {
	return exec.Command(os.Args[0], "-test.run=^TestAdapterTreeProcess$", "--", role, ready)
}

// The fake adapter spawns its worker immediately, before reading an ACP
// request. Keep the stdout pipe open in the worker even if the adapter dies.
func TestAdapterTreeProcess(t *testing.T) {
	i := slices.Index(os.Args, "--")
	if i < 0 || len(os.Args) != i+3 {
		return
	}
	role, ready := os.Args[i+1], os.Args[i+2]
	switch role {
	case "host":
		agent, err := startAdapter(t.Context(), treeCommand("adapter", ready))
		if err != nil {
			t.Fatal(err)
		}
		defer agent.Close()
	case "adapter":
		worker := treeCommand("worker", ready)
		worker.Stdout = os.Stdout
		if err := worker.Start(); err != nil {
			t.Fatal(err)
		}
		defer worker.Wait()
	case "worker":
		if err := os.WriteFile(ready, []byte(strconv.Itoa(os.Getpid())), 0600); err != nil {
			t.Fatal(err)
		}
	}
	time.Sleep(30 * time.Second)
}

func TestWindowsAdapterOwnsChildProcesses(t *testing.T) {
	for _, cause := range []string{"cancel", "adapter exit", "host exit"} {
		t.Run(cause, func(t *testing.T) {
			ready := filepath.Join(t.TempDir(), "worker.pid")
			ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
			defer cancel()
			cmd := treeCommand("adapter", ready)
			if cause == "host exit" {
				cmd = treeCommand("host", ready)
				if err := cmd.Start(); err != nil {
					t.Fatal(err)
				}
				defer cmd.Wait()
				defer cmd.Process.Kill()
			} else {
				agent, err := startAdapter(ctx, cmd)
				if err != nil {
					t.Fatal(err)
				}
				defer agent.Close()
			}
			var worker windows.Handle
			for worker == 0 {
				if ctx.Err() != nil {
					t.Fatal("adapter worker did not start")
				}
				data, _ := os.ReadFile(ready)
				pid, err := strconv.Atoi(string(data))
				if err != nil {
					time.Sleep(20 * time.Millisecond)
					continue
				}
				worker, err = windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(pid))
				if err != nil {
					t.Fatal(err)
				}
			}
			defer windows.CloseHandle(worker)
			if cause == "cancel" {
				cancel()
			} else if err := cmd.Process.Kill(); err != nil {
				t.Fatal(err)
			}
			if status, err := windows.WaitForSingleObject(worker, 5000); status != windows.WAIT_OBJECT_0 || err != nil {
				t.Fatalf("worker survived %s: status=%d err=%v", cause, status, err)
			}
		})
	}
}
