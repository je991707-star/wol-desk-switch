//go:build linux

package autostart

// TODO(linux): manage ~/.config/autostart/rouse-host.desktop
func IsEnabled() (bool, error) {
	return false, ErrNotSupported
}

func SetEnabled(_ bool) error {
	return ErrNotSupported
}
