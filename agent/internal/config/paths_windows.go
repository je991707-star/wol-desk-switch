//go:build windows

package config

import (
	"os"
	"path/filepath"
)

func DefaultConfigPath() string {
	base := os.Getenv("PROGRAMDATA")
	if base == "" {
		base = `C:\ProgramData`
	}
	return filepath.Join(base, "Rouse", "config.json")
}

func LegacyGoConfigDir() string {
	base := os.Getenv("PROGRAMDATA")
	if base == "" {
		base = `C:\ProgramData`
	}
	return filepath.Join(base, "WolAgent")
}

func LegacyGoConfigPath() string {
	return filepath.Join(LegacyGoConfigDir(), "config.json")
}

func LegacyAppSettingsPath() string {
	pf := os.Getenv("ProgramFiles")
	if pf == "" {
		pf = `C:\Program Files`
	}
	return filepath.Join(pf, "WolAgent", "appsettings.json")
}

func DefaultLogDir() string {
	localAppData := os.Getenv("LOCALAPPDATA")
	if localAppData == "" {
		if home, err := os.UserHomeDir(); err == nil {
			localAppData = filepath.Join(home, "AppData", "Local")
		} else {
			localAppData = `C:\ProgramData`
		}
	}
	return filepath.Join(localAppData, "Rouse", "logs")
}
