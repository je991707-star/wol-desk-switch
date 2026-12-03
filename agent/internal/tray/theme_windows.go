//go:build windows

package tray

import "golang.org/x/sys/windows/registry"

const personalizeKeyPath = `Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`

// isSystemLightTheme reports whether Windows taskbar uses light theme
// (SystemUsesLightTheme == 1). Defaults to false (dark taskbar) if unreadable.
func isSystemLightTheme() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, personalizeKeyPath, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()

	v, _, err := k.GetIntegerValue("SystemUsesLightTheme")
	if err != nil {
		return false
	}
	return v == 1
}
