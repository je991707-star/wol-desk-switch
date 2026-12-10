//go:build linux

package autostart

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func desktopEntryPath() (string, error) {
	if xdg := strings.TrimSpace(os.Getenv("XDG_CONFIG_HOME")); xdg != "" {
		return filepath.Join(xdg, "autostart", "rouse-host.desktop"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".config", "autostart", "rouse-host.desktop"), nil
}

func IsEnabled() (bool, error) {
	path, err := desktopEntryPath()
	if err != nil {
		return false, err
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return false, nil
		}
		return false, err
	}
	for _, line := range strings.Split(string(raw), "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.EqualFold(trimmed, "Hidden=true") ||
			strings.EqualFold(trimmed, "X-GNOME-Autostart-enabled=false") {
			return false, nil
		}
	}
	return true, nil
}

func SetEnabled(enabled bool) error {
	path, err := desktopEntryPath()
	if err != nil {
		return err
	}
	if !enabled {
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}

	exePath, err := os.Executable()
	if err != nil {
		return fmt.Errorf("resolve executable path: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}

	content := fmt.Sprintf(`[Desktop Entry]
Type=Application
Version=1.0
Name=Rouse Host
Comment=Rouse Wake-on-LAN & Hardware Monitor Host
Exec=%q
Icon=rouse-host
Terminal=false
Categories=Utility;System;
X-GNOME-Autostart-enabled=true
`, exePath)

	return os.WriteFile(path, []byte(content), 0o644)
}
