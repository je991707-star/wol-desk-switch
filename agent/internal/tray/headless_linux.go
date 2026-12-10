//go:build linux

package tray

import (
	"os"
	"strings"
)

// ShouldRunHeadless returns true when headless mode is explicitly requested or when no
// desktop session (X11/Wayland + session D-Bus for StatusNotifierItem) is available.
func ShouldRunHeadless(explicitHeadless bool) bool {
	if explicitHeadless {
		return true
	}
	hasDisplay := strings.TrimSpace(os.Getenv("DISPLAY")) != "" ||
		strings.TrimSpace(os.Getenv("WAYLAND_DISPLAY")) != ""
	hasDBus := strings.TrimSpace(os.Getenv("DBUS_SESSION_BUS_ADDRESS")) != ""
	return !hasDisplay || !hasDBus
}
