//go:build !windows

package tlscert

import "os"

func replaceFileAtomic(src, dst string) error {
	return os.Rename(src, dst)
}
