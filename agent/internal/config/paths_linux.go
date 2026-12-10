//go:build linux

package config

import (
	"os"
	"path/filepath"
	"strings"
)

const (
	SystemLinuxConfigPath = "/etc/rouse-host/config.json"
	SystemLinuxLogDir     = "/var/log/rouse-host"
)

func DefaultConfigPath() string {
	if env := strings.TrimSpace(os.Getenv("ROUSE_CONFIG_PATH")); env != "" {
		return env
	}
	if os.Geteuid() == 0 {
		return SystemLinuxConfigPath
	}
	// If running as a dedicated system service user (e.g. User=rouse) and /etc/rouse-host/config.json
	// is readable, automatically use the system config path.
	if f, err := os.Open(SystemLinuxConfigPath); err == nil {
		_ = f.Close()
		return SystemLinuxConfigPath
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".config", "rouse-host", "config.json")
}

func LegacyGoConfigDir() string {
	return ""
}

func LegacyGoConfigPath() string {
	return ""
}

func LegacyAppSettingsPath() string {
	return ""
}

func DefaultLogDir() string {
	if env := strings.TrimSpace(os.Getenv("ROUSE_LOG_DIR")); env != "" {
		return env
	}
	if os.Geteuid() == 0 {
		return SystemLinuxLogDir
	}
	if st, err := os.Stat(SystemLinuxLogDir); err == nil && st.IsDir() {
		// Use system log dir only if writable by the current user (e.g. User=rouse).
		probe := filepath.Join(SystemLinuxLogDir, ".write-check")
		if f, wErr := os.OpenFile(probe, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o640); wErr == nil {
			_ = f.Close()
			_ = os.Remove(probe)
			return SystemLinuxLogDir
		}
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".local", "share", "rouse-host", "logs")
}
