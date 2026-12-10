//go:build linux

package power

import (
	"fmt"
	"log/slog"
	"os/exec"
)

func NewController() Controller {
	return newDelayedController(defaultShutdownDelay, executeLinuxPoweroff, executeLinuxCancel)
}

func executeLinuxPoweroff() error {
	// 1. Prefer systemd logind / systemctl poweroff (works with Polkit rule for non-root rouse user)
	if path, err := exec.LookPath("systemctl"); err == nil {
		if out, runErr := exec.Command(path, "poweroff", "--no-wall").CombinedOutput(); runErr == nil {
			return nil
		} else {
			slog.Warn("systemctl poweroff failed, trying fallback", "err", runErr, "output", string(out))
		}
	}

	// 2. Fallback to traditional shutdown / poweroff commands (SysV / OpenRC / root)
	for _, cmd := range [][]string{
		{"shutdown", "-h", "now"},
		{"poweroff"},
	} {
		if path, err := exec.LookPath(cmd[0]); err == nil {
			if out, runErr := exec.Command(path, cmd[1:]...).CombinedOutput(); runErr == nil {
				return nil
			} else {
				slog.Warn("fallback poweroff failed", "cmd", cmd[0], "err", runErr, "output", string(out))
			}
		}
	}

	err := fmt.Errorf("無法執行系統關機（請確認 Polkit 規則或 systemctl/shutdown 權限）")
	slog.Error("linux poweroff failed", "err", err)
	return err
}

func executeLinuxCancel() (CancelResult, error) {
	if path, err := exec.LookPath("shutdown"); err == nil {
		if err := exec.Command(path, "-c").Run(); err == nil {
			return CancelResult{
				Cancelled: true,
				ExitCode:  0,
				Message:   "已取消關機排程",
			}, nil
		}
	}
	return CancelResult{
		Cancelled: false,
		ExitCode:  0,
		Message:   "目前沒有進行中的關機排程",
	}, nil
}
