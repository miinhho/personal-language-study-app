package acp

import (
	"context"
	"errors"
	"os/exec"
	"syscall"
	"unsafe"

	"github.com/ironpark/acp-go/acp1"
	"golang.org/x/sys/windows"
)

// Codex ACP starts its app-server before accepting the first request. Hold
// the adapter until it belongs to a job inherited by the server and tools.
func startAdapter(ctx context.Context, cmd *exec.Cmd) (*acp1.RemoteAgent, error) {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return nil, err
	}
	var limits windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	limits.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	if _, err := windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&limits)), uint32(unsafe.Sizeof(limits))); err != nil {
		windows.CloseHandle(job)
		return nil, err
	}

	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_SUSPENDED | windows.CREATE_NO_WINDOW}
	agent, err := spawn(ctx, cmd)
	if err != nil {
		windows.CloseHandle(job)
		return nil, err
	}
	var setupErr error
	err = cmd.Process.WithHandle(func(h uintptr) {
		process := windows.Handle(h)
		setupErr = windows.AssignProcessToJobObject(job, process)
		if setupErr == nil {
			setupErr = resumeAdapter(process, uint32(cmd.Process.Pid))
		}
	})
	if err = errors.Join(err, setupErr); err != nil {
		_ = cmd.Process.Kill()
		windows.CloseHandle(job)
		_ = agent.Close()
		return nil, err
	}

	// The SDK kills the adapter on cancellation. Watch the process itself:
	// a descendant holding stdout open could otherwise prevent agent.Close
	// from returning. If this host crashes, Windows closes the job for us.
	go func() {
		defer windows.CloseHandle(job)
		_ = cmd.Process.WithHandle(func(h uintptr) {
			_, _ = windows.WaitForSingleObject(windows.Handle(h), windows.INFINITE)
		})
	}()
	return agent, nil
}

// os/exec closes the primary thread handle during Start. A process created
// suspended has not run any user code and has only its initial thread.
func resumeAdapter(process windows.Handle, pid uint32) error {
	threads, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPTHREAD, 0)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(threads)
	entry := windows.ThreadEntry32{Size: uint32(unsafe.Sizeof(windows.ThreadEntry32{}))}
	for err = windows.Thread32First(threads, &entry); err == nil; err = windows.Thread32Next(threads, &entry) {
		if entry.OwnerProcessID != pid {
			continue
		}
		thread, err := windows.OpenThread(windows.THREAD_SUSPEND_RESUME, false, entry.ThreadID)
		if err != nil {
			return err
		}
		defer windows.CloseHandle(thread)
		if status, err := windows.WaitForSingleObject(process, 0); err != nil || status != uint32(windows.WAIT_TIMEOUT) {
			return errors.New("ACP adapter exited before resume")
		}
		_, err = windows.ResumeThread(thread)
		return err
	}
	return err
}
