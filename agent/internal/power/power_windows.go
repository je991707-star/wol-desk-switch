//go:build windows

package power

import (
	"bytes"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"syscall"

	"golang.org/x/sys/windows"
)

type windowsController struct{}

func NewController() Controller {
	return windowsController{}
}

func (windowsController) Shutdown() error {
	exitCode, msg, err := runShutdown("/s", "/t", "10")
	if err != nil && exitCode != 0 {
		return fmt.Errorf("shutdown /s /t 10 failed (exit %d): %s", exitCode, msg)
	}
	return err
}

func (windowsController) Cancel() (CancelResult, error) {
	exitCode, msg, err := runShutdown("/a")
	if err == nil && exitCode == 0 {
		return CancelResult{Cancelled: true, ExitCode: 0, Message: msg}, nil
	}
	if exitCode != 0 {
		// e.g. exit code 1116: no shutdown in progress (matches .NET agent behavior)
		return CancelResult{Cancelled: false, ExitCode: exitCode, Message: msg}, nil
	}
	return CancelResult{}, err
}

func runShutdown(args ...string) (exitCode int, message string, err error) {
	cmd := exec.Command("shutdown.exe", args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CreationFlags: windows.CREATE_NO_WINDOW,
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	runErr := cmd.Run()
	msg := strings.TrimSpace(stderr.String())
	if msg == "" {
		msg = strings.TrimSpace(stdout.String())
	}

	if runErr == nil {
		return 0, msg, nil
	}
	var exitErr *exec.ExitError
	if errors.As(runErr, &exitErr) {
		return exitErr.ExitCode(), msg, runErr
	}
	return -1, msg, runErr
}
