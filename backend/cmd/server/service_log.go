package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strings"

	"github.com/miinhho/personal-language-study-app/backend/internal/generator"
	"github.com/miinhho/personal-language-study-app/backend/internal/publication"
	"google.golang.org/api/googleapi"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// The log is displayed by the Windows status command. Never persist remote
// error text, which may contain account IDs or document data.
func serviceLogger(path string) *slog.Logger {
	return slog.New(slog.NewTextHandler(serviceLog(path), &slog.HandlerOptions{
		ReplaceAttr: func(_ []string, a slog.Attr) slog.Attr {
			switch a.Key {
			case slog.TimeKey, slog.LevelKey, slog.MessageKey, "language", "day", "calls", "model", "mode", "collection", "snapshot", "assignmentExhausted", "deferredUntilTomorrow":
				return a
			case "error":
				err, _ := a.Value.Any().(error)
				return slog.String(a.Key, serviceError(err))
			default:
				return slog.Attr{}
			}
		},
	}))
}

func serviceError(err error) string {
	if err != nil && strings.Contains(err.Error(), "invalid_grant") {
		return "authentication expired - renew PC login"
	}
	if apiErr, ok := errors.AsType[*googleapi.Error](err); ok {
		return fmt.Sprintf("HTTP %d", apiErr.Code)
	}
	for _, reason := range []error{publication.ErrRestored, publication.ErrDeferred, publication.ErrDailyCalls,
		generator.ErrProvider, generator.ErrAssignmentsExhausted, context.DeadlineExceeded, os.ErrPermission, os.ErrNotExist} {
		if errors.Is(err, reason) {
			return reason.Error()
		}
	}
	switch status.Code(err) {
	case codes.Unauthenticated:
		return "authentication failed - renew PC login"
	case codes.PermissionDenied:
		return "permission denied - check PC account and database IAM"
	default:
		return status.Code(err).String()
	}
}

// TextHandler serializes writes. Close the file between infrequent entries.
type serviceLog string

const logLimit = 1024 * 1024

func (l serviceLog) Write(p []byte) (int, error) {
	path := string(l)
	if info, err := os.Stat(path); err == nil && info.Size()+int64(len(p)) > logLimit {
		if err := os.Rename(path, path+".1"); err != nil {
			return 0, err
		}
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0600)
	if err != nil {
		return 0, err
	}
	n, err := f.Write(p)
	return n, errors.Join(err, f.Close())
}
