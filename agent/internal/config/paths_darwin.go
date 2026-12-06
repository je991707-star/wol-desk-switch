//go:build darwin

package config

import (
	"os"
	"path/filepath"
)

func DefaultConfigPath() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "Library", "Application Support", "Rouse", "config.json")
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
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "Library", "Logs", "Rouse")
}
