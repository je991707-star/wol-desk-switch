//go:build !windows && !linux

package diagnostics

import (
	"context"
	"log/slog"
	"time"
)

type stubChecker struct{}

func NewChecker(_ string, _ *slog.Logger) Checker {
	return stubChecker{}
}

func (stubChecker) Run(_ context.Context) Report {
	return Report{
		Supported: false,
		Message:   "目前僅支援於 Windows 執行 WOL 系統檢查",
		CheckedAt: time.Now().UTC().Format(time.RFC3339),
		Items:     []CheckItem{},
	}
}

func RunFix(_ context.Context, _ string, _ string, _ *slog.Logger) error {
	return ErrNotSupported
}

func LaunchElevatedFix(_ context.Context, _ string, _ *slog.Logger) error {
	return ErrNotSupported
}
