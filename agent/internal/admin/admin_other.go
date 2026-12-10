//go:build !windows && !linux

package admin

import "log/slog"

func IsElevated() bool {
	return false
}

func RunInitConfig(_ string, _ *slog.Logger) error {
	return ErrNotSupported
}

func RunCleanupLegacy(_ string, _ *slog.Logger) error {
	return ErrNotSupported
}

func RunFirewall(_ string, _ string, _ *slog.Logger) error {
	return ErrNotSupported
}

func RunFirewallHTTPS(_ string, _ string, _ *slog.Logger) error {
	return ErrNotSupported
}

func RunQuit(_ string, _ *slog.Logger) error {
	return ErrNotSupported
}

func LaunchElevatedRegenKey(_ *slog.Logger) error {
	return ErrNotSupported
}

func LaunchElevatedRegenCert(_ string, _ *slog.Logger) error {
	return ErrNotSupported
}
