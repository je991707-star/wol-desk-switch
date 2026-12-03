//go:build linux

package config

import (
	"os"
	"path/filepath"
)

func DefaultConfigPath() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".config", "wolagent", "config.json")
}

func LegacyAppSettingsPath() string {
	return ""
}

func DefaultLogDir() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".local", "share", "wolagent", "logs")
}
