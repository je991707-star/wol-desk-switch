//go:build darwin

package autostart

// TODO(darwin): manage ~/Library/LaunchAgents/com.rouse.host.plist
func IsEnabled() (bool, error) {
	return false, ErrNotSupported
}

func SetEnabled(_ bool) error {
	return ErrNotSupported
}
