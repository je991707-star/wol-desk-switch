//go:build !windows

package tlscert

import "os"

func CurrentUserSIDString() string {
	return ""
}

func applyPrivateKeyACL(path string, _ string) error {
	return os.Chmod(path, 0o600)
}
