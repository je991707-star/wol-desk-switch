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

	"rouse-host/internal/config"
	"rouse-host/internal/tlscert"
)

const (
	runKeyPath            = `Software\Microsoft\Windows\CurrentVersion\Run`
	approvedKeyPath       = `Software\Microsoft\Windows\CurrentVersion\Explorer\StartupApproved\Run`
	seeMaskNoCloseProcess = 0x00000040
	seeMaskFlagNoUI       = 0x00000400
	swHide                = 0
	errCancelledCode      = 1223
)

var (
	shell32DLL          = windows.NewLazySystemDLL("shell32.dll")
	procShellExecuteExW = shell32DLL.NewProc("ShellExecuteExW")
	quitTargetProcesses = []string{"rouse-host.exe", "wolagent.exe", "WolAgent.exe"}
)

type shellExecuteInfoW struct {
	cbSize       uint32
	fMask        uint32
	hwnd         uintptr
	lpVerb       *uint16
	lpFile       *uint16
	lpParameters *uint16
	lpDirectory  *uint16
	nShow        int32
	hInstApp     uintptr
	lpIDList     uintptr
	lpClass      *uint16
	hkeyClass    uintptr
	dwHotKey     uint32
	hIconMonitor uintptr
	hProcess     windows.Handle
}

// LaunchElevatedRegenKey spawns rouse-host.exe --regen-key via UAC ("runas")
// when config.json in ProgramData is not writable by a standard user.
func LaunchElevatedRegenKey(logger *slog.Logger) error {
	return launchElevatedCommand("--regen-key", "重新產生 API Key", logger)
}

// LaunchElevatedRegenCert spawns rouse-host.exe --regen-cert via UAC ("runas")
// passing the caller's user SID so the non-admin tray process can read the regenerated private key.
func LaunchElevatedRegenCert(keyReaderSID string, logger *slog.Logger) error {
	params := "--regen-cert"
	if sid := strings.TrimSpace(keyReaderSID); sid != "" {
		params += " --key-reader-sid " + sid
	}
	return launchElevatedCommand(params, "重新產生憑證", logger)
}

func launchElevatedCommand(params string, label string, logger *slog.Logger) error {
	if logger == nil {
		logger = slog.Default()
	}
	exePath, err := os.Executable()
	if err != nil {
		return fmt.Errorf("resolve executable path: %w", err)
	}
	verbPtr, _ := windows.UTF16PtrFromString("runas")
	filePtr, _ := windows.UTF16PtrFromString(exePath)
	paramsPtr, _ := windows.UTF16PtrFromString(params)

	var sei shellExecuteInfoW
	sei.cbSize = uint32(unsafe.Sizeof(sei))
	sei.fMask = seeMaskNoCloseProcess | seeMaskFlagNoUI
	sei.lpVerb = verbPtr
	sei.lpFile = filePtr
	sei.lpParameters = paramsPtr
	sei.nShow = swHide

	r1, _, callErr := procShellExecuteExW.Call(uintptr(unsafe.Pointer(&sei)))
	if r1 == 0 {
		if errno, ok := callErr.(syscall.Errno); ok && uintptr(errno) == errCancelledCode {
			logger.Info("user cancelled UAC prompt", "params", params)
			return ErrCancelled
		}
		return fmt.Errorf("ShellExecuteExW(runas) failed: %w", callErr)
	}
	if sei.hProcess != 0 {
		defer windows.CloseHandle(sei.hProcess)
		waitRes, waitErr := windows.WaitForSingleObject(sei.hProcess, 30_000)
		if waitErr != nil {
			return fmt.Errorf("wait elevated process: %w", waitErr)
		}
		if waitRes == uint32(windows.WAIT_TIMEOUT) {
			return fmt.Errorf("%s逾時", label)
		}
		var exitCode uint32
		if err := windows.GetExitCodeProcess(sei.hProcess, &exitCode); err != nil {
			return fmt.Errorf("get elevated exit code: %w", err)
		}
		if exitCode != 0 {
			return fmt.Errorf("%s失敗（錯誤代碼 %d）", label, exitCode)
		}
	}
	return nil
}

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

// RunInitConfig verifies admin privileges, initializes/migrates C:\ProgramData\Rouse\config.json,
// and ensures the self-signed HTTPS certificate and private key exist (never overwriting existing cert).
func RunInitConfig(keyReaderSID string, logger *slog.Logger) error {
	if !IsElevated() {
		return ErrAdminRequired
	}
	cfg, source, err := InitConfigWithLegacyGo(
		config.DefaultConfigPath(),
		config.LegacyGoConfigPath(),
		config.LegacyAppSettingsPath(),
		logger,
	)
	if err != nil {
		return err
	}
	bundle, certCreated, certErr := tlscert.LoadOrGenerate(
		tlscert.DefaultCertPath(),
		tlscert.DefaultKeyPath(),
		keyReaderSID,
	)
	if certErr != nil {
		return fmt.Errorf("init tls cert: %w", certErr)
	}
	if logger != nil {
		logger.Info("init-config completed",
			"path", config.DefaultConfigPath(),
			"migrationSource", source,
			"port", cfg.Port,
			"certCreated", certCreated,
			"certFingerprint", tlscert.ShortFingerprint(bundle.Fingerprint),
		)
	}
	return nil
}

// RunCleanupLegacy stops and removes legacy .NET and Go WolAgent installations:
// legacy Windows service, processes, registry Run/StartupApproved entries, legacy firewall rules,
// legacy install files/shortcuts, and C:\ProgramData\WolAgent (only after confirming new config exists).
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
			if !strings.Contains(out, "1060") && !strings.Contains(out, "1072") {
				return fmt.Errorf("delete legacy service %s: %w (%s)", LegacyServiceName, err, out)
			}
		}
		logger.Info("deleted legacy Windows service", "service", LegacyServiceName)
	}

	// 2. Stop legacy processes (both .NET and Go WolAgent)
	myPID := uint32(os.Getpid())
	killProcessesByName([]string{"WolAgentGui.exe", "WolAgent.exe", "wolagent.exe"}, myPID, logger)
	time.Sleep(300 * time.Millisecond)

	// 3. Remove legacy Run & StartupApproved registry values (WolAgent & WolAgentGui)
	removeLegacyRegistryEntries(logger)

	// 4. Remove legacy WolAgent firewall rules
	removeLegacyFirewallRules(ctx, logger)

	// 5. Remove legacy Start Menu shortcut and legacy install files
	removeLegacyStartMenuShortcut(logger)

	legacyDir := filepath.Dir(config.LegacyAppSettingsPath())
	dirsToClean := []string{legacyDir}
	if installDir != "" && !strings.EqualFold(filepath.Clean(installDir), filepath.Clean(legacyDir)) {
		dirsToClean = append(dirsToClean, installDir)
	}
	for _, dir := range dirsToClean {
		if err := RemoveLegacyFiles(dir, logger); err != nil {
			return err
		}
	}
	// Remove old C:\Program Files\WolAgent directory if now empty
	if err := os.Remove(legacyDir); err == nil {
		logger.Info("removed empty legacy install dir", "path", legacyDir)
	}

	// 6. Remove legacy Go config dir (C:\ProgramData\WolAgent) ONLY if new Rouse config exists
	if _, err := RemoveLegacyGoConfigDir(config.DefaultConfigPath(), config.LegacyGoConfigDir(), logger); err != nil {
		return err
	}

	logger.Info("cleanup-legacy completed", "installDir", installDir)
	return nil
}

// RunFirewall adds or removes the Private-profile inbound firewall rules (HTTP 47800, HTTPS 47801, ICMPv4 Echo).
// When adding, legacy WolAgent rule names are removed first to avoid stale duplicates.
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
	if cfg, err := config.LoadReadOnly(config.DefaultConfigPath()); err == nil && cfg.Port > 0 {
		port = cfg.Port
	}
	if programPath == "" {
		if exe, err := os.Executable(); err == nil {
			programPath = exe
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	if action == "add" {
		removeLegacyFirewallRules(ctx, logger)
	}

	specs := BuildFirewallRuleSpecs(port, programPath)
	for _, spec := range specs {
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

// RunFirewallHTTPS adds or removes only the Private-profile inbound TCP 47801 rule.
func RunFirewallHTTPS(action string, programPath string, logger *slog.Logger) error {
	if logger == nil {
		logger = slog.Default()
	}
	if !IsElevated() {
		return ErrAdminRequired
	}
	if action != "add" && action != "remove" {
		return fmt.Errorf("unsupported firewall action %q (expected add or remove)", action)
	}
	if programPath == "" {
		if exe, err := os.Executable(); err == nil {
			programPath = exe
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	spec := BuildHTTPSFirewallRuleSpec(config.DefaultHTTPSPort, programPath)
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
		logger.Info("added firewall rule", "name", spec.Name, "port", config.DefaultHTTPSPort)
	}
	return nil
}

// RunQuit asks any running rouse-host.exe or legacy wolagent.exe instance to exit gracefully
// via loopback /quit, waiting up to 10 seconds before force-terminating remaining processes.
func RunQuit(quitURL string, logger *slog.Logger) error {
	if logger == nil {
		logger = slog.Default()
	}

	myPID := uint32(os.Getpid())
	otherPIDs := findProcessesByName(quitTargetProcesses, myPID)
	if len(otherPIDs) == 0 {
		logger.Info("no other rouse-host or legacy wolagent process running")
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
		remaining := findProcessesByName(quitTargetProcesses, myPID)
		if len(remaining) == 0 {
			logger.Info("running host process exited gracefully")
			return nil
		}
		time.Sleep(200 * time.Millisecond)
	}

	// Force terminate after 10s timeout
	logger.Warn("host process did not exit within 10s; force terminating")
	killProcessesByName(quitTargetProcesses, myPID, logger)

	verifyDeadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(verifyDeadline) {
		if len(findProcessesByName(quitTargetProcesses, myPID)) == 0 {
			return nil
		}
		time.Sleep(150 * time.Millisecond)
	}

	if rem := findProcessesByName(quitTargetProcesses, myPID); len(rem) > 0 {
		return fmt.Errorf("failed to stop running host process (pids: %v)", rem)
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

func removeLegacyFirewallRules(ctx context.Context, logger *slog.Logger) {
	for _, name := range LegacyFirewallRuleNames {
		if firewallRuleExists(ctx, name) {
			if out, err := runHidden(ctx, "netsh.exe", "advfirewall", "firewall", "delete", "rule", "name="+name); err != nil {
				logger.Warn("failed to delete legacy firewall rule", "name", name, "err", err, "out", out)
			} else {
				logger.Info("removed legacy firewall rule", "name", name)
			}
		}
	}
}

func removeLegacyStartMenuShortcut(logger *slog.Logger) {
	base := os.Getenv("PROGRAMDATA")
	if base == "" {
		base = `C:\ProgramData`
	}
	shortcut := filepath.Join(base, "Microsoft", "Windows", "Start Menu", "Programs", "WolAgent.lnk")
	if err := os.Remove(shortcut); err == nil {
		logger.Info("removed legacy Start Menu shortcut", "path", shortcut)
	}
}

func removeLegacyRegistryEntries(logger *slog.Logger) {
	for _, name := range []string{LegacyRunValueName, LegacyGuiRunName} {
		deleteRegValueIfPresent(registry.LOCAL_MACHINE, runKeyPath, name, logger)
		deleteRegValueIfPresent(registry.CURRENT_USER, runKeyPath, name, logger)
		deleteRegValueIfPresent(registry.CURRENT_USER, approvedKeyPath, name, logger)
	}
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
