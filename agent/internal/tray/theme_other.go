//go:build !windows

package tray

// isSystemLightTheme defaults to dark taskbar on non-Windows platforms.
func isSystemLightTheme() bool {
	return false
}
