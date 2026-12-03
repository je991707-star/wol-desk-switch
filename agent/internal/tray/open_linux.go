//go:build linux

package tray

import "os/exec"

func OpenURL(url string) error {
	return exec.Command("xdg-open", url).Start()
}

func OpenFolder(path string) error {
	return exec.Command("xdg-open", path).Start()
}
