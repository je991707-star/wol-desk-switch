//go:build windows

package admin

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	"wolagent/internal/config"
)

const (
	runKeyPath      = `Software\Microsoft\Windows\CurrentVersion\Run`
	approvedKeyPath = `Software\Microsoft\Windows\CurrentVersion\Explorer\StartupApproved\Run`
)

// IsElevated checks whether the current process holds Administrator privileges.
// Never triggers UAC.
func IsElevated() bool {
	var sid *windows.SID
	err := windows.AllocateAndInitializeSid(
		&windows.SECURITY_NT_AUTHORITY,
		2,
		windows.SECURITY_BUILTIN_DOMAIN_RID,
		windows.DOMAIN_ALIAS_RID_ADMINS,
		0, 0, 0, 0, 0, 0,
		&sid,
	)
	if err != nil {
		return false
	}
	defer windows.FreeSid(sid)

	token := windows.Token(0)
	member, err := token.IsMember(sid)
	return err == nil && member
}

func runHidden(ctx context.Context, name string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: windows.CREATE_NO_WINDOW,
	}
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	err := cmd.Run()
	return strings.TrimSpace(out.String()), err
}

// RunInitConfig verifies admin privileges and initializes/migrates C:\ProgramData\WolAgent\config.json.
func RunInitConfig(logger *slog.Logger) error {
	if !IsElevated() {
		return ErrAdminRequired
	}
	cfg, migrated, err := InitConfig(config.DefaultConfigPath(), config.LegacyAppSettingsPath(), logger)
	if err != nil {
		return err
	}
	if logger != nil {
		logger.Info("init-config completed", "path", config.DefaultConfigPath(), "migrated", migrated, "port", cfg.Port)
	}
	return nil
}

// RunCleanupLegacy stops and removes legacy .NET service, processes, registry Run entries, and legacy files.
// appsettings.json is intentionally preserved here until RunInitConfig migrates and removes it.
func RunCleanupLegacy(installDir string, logger *slog.Logger) error {
	if logger == nil {
		logger = slog.Default()
	}
	if !IsElevated() {
		return ErrAdminRequired
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	// 1. Stop and delete legacy .NET Windows service "WolAgent" if installed
	if serviceExists(ctx, LegacyServiceName) {
		logger.Info("stopping legacy Windows service", "service", LegacyServiceName)
		_, _ = runHidden(ctx, "sc.exe", "stop", LegacyServiceName)
		waitServiceStopped(ctx, LegacyServiceName, 15*time.Second)

		if out, err := runHidden(ctx, "sc.exe", "delete", LegacyServiceName); err != nil {
			// Ignore ERROR_SERVICE_MARKED_FOR_DELETE (1072) or ERROR_SERVICE_DOES_NOT_EXIST (1060)
			if !strings.Contains(out, "1060") && !strings.Contains(out, "1072") {
				return fmt.Errorf("delete legacy service %s: %w (%s)", LegacyServiceName, err, out)
			}
		}
		logger.Info("deleted legacy Windows service", "service", LegacyServiceName)
	}

	// 2. Stop legacy processes (WolAgentGui.exe and any other WolAgent.exe != current PID)
	myPID := uint32(os.Getpid())
	killProcessesByName([]string{"WolAgentGui.exe", "WolAgent.exe", "wolagent.exe"}, myPID, logger)
	time.Sleep(300 * time.Millisecond)

	// 3. Remove legacy Run & StartupApproved registry values pointing to old .NET executables
	removeLegacyRegistryEntries(logger)

	// 4. Remove legacy .NET files (except wolagent.exe & appsettings.json)
	if installDir == "" {
		installDir = filepath.Dir(config.LegacyAppSettingsPath())
	}
	if err := RemoveLegacyFiles(installDir, logger); err != nil {
		return err
	}

	logger.Info("cleanup-legacy completed", "installDir", installDir)
	return nil
}

// RunFirewall adds or removes the two fixed Private-profile inbound firewall rules.
func RunFirewall(action string, programPath string, logger *slog.Logger) error {
	if logger == nil {
		logger = slog.Default()
	}
	if !IsElevated() {
		return ErrAdminRequired
	}
	if action != "add" && action != "remove" {
		return fmt.Errorf("unsupported firewall action %q (expected add or remove)", action)
	}

	port := config.DefaultPort
	if cfg, _, err := config.LoadOrInit(config.DefaultConfigPath(), ""); err == nil && cfg.Port > 0 {
		port = cfg.Port
	}
	if programPath == "" {
		if exe, err := os.Executable(); err == nil {
			programPath = exe
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	specs := BuildFirewallRuleSpecs(port, programPath)
	for _, spec := range specs {
		// Always delete existing rules with the exact name first to prevent duplicates.
		if firewallRuleExists(ctx, spec.Name) {
			if out, err := runHidden(ctx, "netsh.exe", spec.DeleteArgs...); err != nil {
				return fmt.Errorf("delete firewall rule %q: %w (%s)", spec.Name, err, out)
			}
			logger.Info("removed firewall rule", "name", spec.Name)
		}

		if action == "add" {
			if out, err := runHidden(ctx, "netsh.exe", spec.AddArgs...); err != nil {
				return fmt.Errorf("add firewall rule %q: %w (%s)", spec.Name, err, out)
			}
			logger.Info("added firewall rule", "name", spec.Name, "port", port)
		}
	}

	return nil
}

// RunQuit asks any running wolagent.exe instance to exit gracefully via loopback /quit,
// waiting up to 10 seconds before force-terminating remaining processes.
func RunQuit(quitURL string, logger *slog.Logger) error {
	if logger == nil {
		logger = slog.Default()
	}

	myPID := uint32(os.Getpid())
	otherPIDs := findProcessesByName([]string{"wolagent.exe", "WolAgent.exe"}, myPID)
	if len(otherPIDs) == 0 {
		logger.Info("no other wolagent.exe process running")
		return nil
	}

	// Send loopback-only graceful quit request
	if quitURL != "" {
		client := &http.Client{Timeout: 2 * time.Second}
		req, err := http.NewRequest(http.MethodPost, quitURL, nil)
		if err == nil {
			resp, reqErr := client.Do(req)
			if reqErr == nil {
				_ = resp.Body.Close()
				logger.Info("sent graceful quit request", "url", quitURL, "status", resp.StatusCode)
			} else {
				logger.Warn("graceful quit request failed", "url", quitURL, "err", reqErr)
			}
		}
	}

	// Wait up to 10 seconds for graceful exit
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		remaining := findProcessesByName([]string{"wolagent.exe", "WolAgent.exe"}, myPID)
		if len(remaining) == 0 {
			logger.Info("wolagent.exe exited gracefully")
			return nil
		}
		time.Sleep(200 * time.Millisecond)
	}

	// Force terminate after 10s timeout
	logger.Warn("wolagent.exe did not exit within 10s; force terminating")
	killProcessesByName([]string{"wolagent.exe", "WolAgent.exe"}, myPID, logger)

	// Verify exited
	verifyDeadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(verifyDeadline) {
		if len(findProcessesByName([]string{"wolagent.exe", "WolAgent.exe"}, myPID)) == 0 {
			return nil
		}
		time.Sleep(150 * time.Millisecond)
	}

	if rem := findProcessesByName([]string{"wolagent.exe", "WolAgent.exe"}, myPID); len(rem) > 0 {
		return fmt.Errorf("failed to stop running wolagent.exe (pids: %v)", rem)
	}
	return nil
}

func serviceExists(ctx context.Context, name string) bool {
	_, err := runHidden(ctx, "sc.exe", "query", name)
	return err == nil
}

func waitServiceStopped(ctx context.Context, name string, timeout time.Duration) {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		out, err := runHidden(ctx, "sc.exe", "query", name)
		if err != nil || strings.Contains(out, "STOPPED") {
			return
		}
		time.Sleep(300 * time.Millisecond)
	}
}

func firewallRuleExists(ctx context.Context, name string) bool {
	_, err := runHidden(ctx, "netsh.exe", "advfirewall", "firewall", "show", "rule", "name="+name)
	return err == nil
}

func removeLegacyRegistryEntries(logger *slog.Logger) {
	// Remove any HKCU Run entries for WolAgent or WolAgentGui (installer uses HKLM Run)
	deleteRegValueIfPresent(registry.CURRENT_USER, runKeyPath, RunValueName, logger)
	deleteRegValueIfPresent(registry.CURRENT_USER, runKeyPath, LegacyGuiRunName, logger)
	deleteRegValueIfPresent(registry.LOCAL_MACHINE, runKeyPath, LegacyGuiRunName, logger)
	deleteRegValueIfPresent(registry.CURRENT_USER, approvedKeyPath, LegacyGuiRunName, logger)

	// Remove HKLM Run "WolAgent" only if it points to legacy WolAgentGui.exe or old path
	if val, ok := readRegStringValue(registry.LOCAL_MACHINE, runKeyPath, RunValueName); ok {
		lower := strings.ToLower(val)
		if strings.Contains(lower, "wolagentgui.exe") {
			deleteRegValueIfPresent(registry.LOCAL_MACHINE, runKeyPath, RunValueName, logger)
			deleteRegValueIfPresent(registry.CURRENT_USER, approvedKeyPath, RunValueName, logger)
		}
	}
}

func readRegStringValue(root registry.Key, keyPath, name string) (string, bool) {
	k, err := registry.OpenKey(root, keyPath, registry.QUERY_VALUE)
	if err != nil {
		return "", false
	}
	defer k.Close()
	val, _, err := k.GetStringValue(name)
	if err != nil {
		return "", false
	}
	return val, true
}

func deleteRegValueIfPresent(root registry.Key, keyPath, name string, logger *slog.Logger) {
	k, err := registry.OpenKey(root, keyPath, registry.SET_VALUE|registry.QUERY_VALUE)
	if err != nil {
		return
	}
	defer k.Close()
	if err := k.DeleteValue(name); err == nil {
		logger.Info("removed registry value", "key", keyPath, "name", name)
	}
}

func findProcessesByName(names []string, excludePID uint32) []uint32 {
	want := make(map[string]struct{}, len(names))
	for _, n := range names {
		want[strings.ToLower(n)] = struct{}{}
	}

	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil
	}
	defer windows.CloseHandle(snap)

	var entry windows.ProcessEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))
	if err := windows.Process32First(snap, &entry); err != nil {
		return nil
	}

	var pids []uint32
	for {
		exeName := strings.ToLower(windows.UTF16ToString(entry.ExeFile[:]))
		if _, ok := want[exeName]; ok && entry.ProcessID != excludePID {
			pids = append(pids, entry.ProcessID)
		}
		if err := windows.Process32Next(snap, &entry); err != nil {
			if errors.Is(err, windows.ERROR_NO_MORE_FILES) {
				break
			}
			break
		}
	}
	return pids
}

func killProcessesByName(names []string, excludePID uint32, logger *slog.Logger) {
	pids := findProcessesByName(names, excludePID)
	for _, pid := range pids {
		h, err := windows.OpenProcess(windows.PROCESS_TERMINATE, false, pid)
		if err != nil {
			// Fallback to taskkill if OpenProcess fails
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			_, _ = runHidden(ctx, "taskkill.exe", "/F", "/PID", strconv.FormatUint(uint64(pid), 10))
			cancel()
			continue
		}
		_ = windows.TerminateProcess(h, 1)
		_ = windows.CloseHandle(h)
		logger.Info("terminated process", "pid", pid)
	}
}
