//go:build !windows

package tray

import "log/slog"

func ConfirmExit() bool {
	return true
}

func ShowWarning(title, message string) {
	slog.Warn(title, "message", message)
}
