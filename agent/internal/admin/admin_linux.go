//go:build linux

package admin

import (
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"time"

	"rouse-host/internal/config"
	"rouse-host/internal/tlscert"
)

func IsElevated() bool {
	return os.Geteuid() == 0
}

func RunInitConfig(_ string, logger *slog.Logger) error {
	cfgPath := config.EffectiveConfigPath()
	cfg, _, err := config.LoadOrInitWithLegacyGo(cfgPath, "", "")
	if err != nil {
		return fmt.Errorf("init config %s: %w", cfgPath, err)
	}
	if logger != nil {
		logger.Info("config initialized", "path", cfgPath, "port", cfg.Port)
	}

	certPath := tlscert.DefaultCertPath()
	keyPath := tlscert.DefaultKeyPath()
	bundle, created, err := tlscert.LoadOrGenerate(certPath, keyPath, "")
	if err != nil {
		return fmt.Errorf("init tls cert %s: %w", certPath, err)
	}
	if logger != nil {
		logger.Info("tls certificate ready", "path", certPath, "created", created, "fingerprint", tlscert.ShortFingerprint(bundle.Fingerprint))
	}
	return nil
}

func RunCleanupLegacy(_ string, _ *slog.Logger) error {
	// No legacy Windows WolAgent installations to clean up on Linux.
	return nil
}

func RunFirewall(action string, _ string, logger *slog.Logger) error {
	if !IsElevated() {
		return fmt.Errorf("設定防火牆規則需要 root 權限（請使用 sudo）")
	}
	return runLinuxFirewallPorts(action, []int{config.DefaultHTTPSPort, config.DefaultPort}, logger)
}

func RunFirewallHTTPS(action string, _ string, logger *slog.Logger) error {
	if !IsElevated() {
		return fmt.Errorf("設定防火牆規則需要 root 權限（請使用 sudo）")
	}
	return runLinuxFirewallPorts(action, []int{config.DefaultHTTPSPort}, logger)
}

func runLinuxFirewallPorts(action string, ports []int, logger *slog.Logger) error {
	act := strings.ToLower(strings.TrimSpace(action))
	if act != "add" && act != "remove" {
		return fmt.Errorf("不支援的防火牆操作：%s（僅支援 add 或 remove）", action)
	}

	// 1. Prefer ufw if installed and active
	if ufwPath, err := exec.LookPath("ufw"); err == nil {
		out, _ := exec.Command(ufwPath, "status").CombinedOutput()
		if strings.Contains(strings.ToLower(string(out)), "status: active") {
			for _, port := range ports {
				var args []string
				if act == "add" {
					args = []string{"allow", fmt.Sprintf("%d/tcp", port), "comment", "Rouse Host"}
				} else {
					args = []string{"--force", "delete", "allow", fmt.Sprintf("%d/tcp", port)}
				}
				cmdOut, runErr := exec.Command(ufwPath, args...).CombinedOutput()
				if runErr != nil && act == "add" {
					return fmt.Errorf("ufw %v 失敗：%v（%s）", args, runErr, strings.TrimSpace(string(cmdOut)))
				}
			}
			if logger != nil {
				logger.Info("updated ufw firewall rules", "action", act, "ports", ports)
			}
			return nil
		}
	}

	// 2. Try firewalld (firewall-cmd) if installed and running
	if fwPath, err := exec.LookPath("firewall-cmd"); err == nil {
		if err := exec.Command(fwPath, "--state").Run(); err == nil {
			flag := "--add-port"
			if act == "remove" {
				flag = "--remove-port"
			}
			for _, port := range ports {
				spec := fmt.Sprintf("%s=%d/tcp", flag, port)
				cmdOut, runErr := exec.Command(fwPath, "--permanent", spec).CombinedOutput()
				if runErr != nil && act == "add" {
					return fmt.Errorf("firewall-cmd %s 失敗：%v（%s）", spec, runErr, strings.TrimSpace(string(cmdOut)))
				}
			}
			if cmdOut, runErr := exec.Command(fwPath, "--reload").CombinedOutput(); runErr != nil {
				return fmt.Errorf("firewall-cmd --reload 失敗：%v（%s）", runErr, strings.TrimSpace(string(cmdOut)))
			}
			if logger != nil {
				logger.Info("updated firewalld rules", "action", act, "ports", ports)
			}
			return nil
		}
	}

	if logger != nil {
		logger.Info("no active ufw/firewalld detected; skipping firewall change", "action", act)
	}
	return nil
}

func RunQuit(quitURL string, logger *slog.Logger) error {
	client := &http.Client{Timeout: 2 * time.Second}
	resp, err := client.Post(quitURL, "application/json", nil)
	if err != nil {
		if logger != nil {
			logger.Info("no running Rouse Host responded to /quit", "err", err)
		}
		return nil
	}
	_ = resp.Body.Close()
	if logger != nil {
		logger.Info("sent /quit to running Rouse Host", "status", resp.StatusCode)
	}
	return nil
}

func LaunchElevatedRegenKey(logger *slog.Logger) error {
	return runPkexecSelf([]string{"--regen-key", "--config", config.EffectiveConfigPath()}, logger)
}

func LaunchElevatedRegenCert(_ string, logger *slog.Logger) error {
	return runPkexecSelf([]string{"--regen-cert", "--config", config.EffectiveConfigPath()}, logger)
}

func runPkexecSelf(args []string, logger *slog.Logger) error {
	exePath, err := os.Executable()
	if err != nil {
		return fmt.Errorf("無法取得執行檔路徑：%w", err)
	}
	pkexecPath, err := exec.LookPath("pkexec")
	if err != nil {
		return fmt.Errorf("權限不足且找不到 pkexec，請改於終端機執行：sudo %s %s", exePath, strings.Join(args, " "))
	}
	cmdArgs := append([]string{exePath}, args...)
	if logger != nil {
		logger.Info("invoking pkexec", "args", cmdArgs)
	}
	out, err := exec.Command(pkexecPath, cmdArgs...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("提權執行失敗：%v（%s）", err, strings.TrimSpace(string(out)))
	}
	return nil
}
