package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/shirou/gopsutil/v4/host"
	"github.com/skip2/go-qrcode"
	"gopkg.in/natefinch/lumberjack.v2"

	"rouse-host/internal/admin"
	"rouse-host/internal/api"
	"rouse-host/internal/config"
	"rouse-host/internal/diagnostics"
	"rouse-host/internal/metrics"
	"rouse-host/internal/netinfo"
	"rouse-host/internal/pairing"
	"rouse-host/internal/power"
	"rouse-host/internal/tlscert"
	"rouse-host/internal/tray"
	"rouse-host/internal/version"
)

func main() {
	// Parse global --config override first so subcommands and normal startup share the same path.
	rawArgs := os.Args[1:]
	if cfgOverride := parseFlagValue(rawArgs, "--config"); cfgOverride != "" {
		config.SetConfigPathOverride(cfgOverride)
	}
	cliArgs := stripFlagWithValue(rawArgs, "--config")

	explicitHeadless := hasFlag(cliArgs, "--headless")
	runHeadless := tray.ShouldRunHeadless(explicitHeadless)

	logDir := config.DefaultLogDir()
	_ = os.MkdirAll(logDir, 0o755)
	logWriter := &lumberjack.Logger{
		Filename:   filepath.Join(logDir, "rouse-host.log"),
		MaxSize:    10, // MB
		MaxBackups: 7,
		MaxAge:     7, // days
		Compress:   false,
	}
	defer logWriter.Close()

	var logSink io.Writer = logWriter
	if runHeadless {
		logSink = io.MultiWriter(logWriter, os.Stderr)
	}
	logger := slog.New(slog.NewTextHandler(logSink, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	}))
	slog.SetDefault(logger)

	// Handle one-shot CLI subcommands before starting HTTP servers or system tray.
	if handled, exitCode := dispatchSubcommand(cliArgs, logger); handled {
		_ = logWriter.Close()
		os.Exit(exitCode)
	}

	openPairOnStart := hasFlag(cliArgs, "--open-pair")
	logger.Info("Rouse Host starting", "version", version.Clean(version.Version), "pid", os.Getpid(), "headless", runHeadless)

	cfgPath := config.EffectiveConfigPath()
	cfg, migrationSource, err := config.LoadOrInitWithLegacyGo(
		cfgPath,
		config.LegacyGoConfigPath(),
		config.LegacyAppSettingsPath(),
	)
	if err != nil {
		logger.Error("load config failed", "path", cfgPath, "err", err)
		tray.ShowWarning("Rouse Host 啟動失敗", fmt.Sprintf("無法讀取設定檔：%v", err))
		os.Exit(1)
	}
	switch migrationSource {
	case config.MigrationLegacyGo:
		logger.Info("copied legacy WolAgent config.json to Rouse config.json", "from", config.LegacyGoConfigPath(), "to", cfgPath)
	case config.MigrationLegacyDotNet:
		logger.Info("migrated legacy appsettings.json to config.json", "path", cfgPath)
	}

	certPath := tlscert.DefaultCertPath()
	keyPath := tlscert.DefaultKeyPath()
	certBundle, certCreated, certErr := tlscert.LoadOrGenerate(certPath, keyPath, tlscert.CurrentUserSIDString())
	if certErr != nil {
		logger.Error("load or generate TLS certificate failed", "cert", certPath, "err", certErr)
		tray.ShowWarning("Rouse Host 啟動失敗", fmt.Sprintf("無法載入或建立 HTTPS 憑證：%v", certErr))
		os.Exit(1)
	}
	if certCreated {
		logger.Info("generated self-signed HTTPS certificate", "fingerprint", tlscert.ShortFingerprint(certBundle.Fingerprint))
	}
	certStore := tlscert.NewCertStore(certBundle)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	collector := metrics.NewSystemCollector(cfg.MAC, logger)
	sampler := metrics.NewSampler(collector, logger)
	go sampler.Run(ctx)

	hostname, _ := os.Hostname()
	resolveMAC := func() string {
		info, err := netinfo.ResolvePrimary(cfg.MAC)
		if err != nil {
			logger.Warn("resolve primary MAC failed", "err", err)
			return ""
		}
		return info.MAC
	}

	phoneTracker := api.NewPhoneTracker()
	keyStore := config.NewKeyStore(cfg.APIKey)

	var apiStateMu sync.RWMutex
	apiRunning := true
	apiErrMsg := ""

	apiHandler := api.NewHandler(api.Dependencies{
		APIKeyProvider: keyStore.Get,
		HealthProvider: func(rctx context.Context) api.HealthResponse {
			up, _ := host.UptimeWithContext(rctx)
			return api.HealthResponse{
				Hostname:  hostname,
				MAC:       resolveMAC(),
				UptimeSec: int64(up),
			}
		},
		Metrics:      sampler,
		Power:        power.NewController(),
		PhoneTracker: phoneTracker,
		Logger:       logger,
	})

	httpAddr := fmt.Sprintf("0.0.0.0:%d", cfg.Port)
	httpsAddr := fmt.Sprintf("0.0.0.0:%d", config.DefaultHTTPSPort)

	runningServers, err := api.StartServers(api.ServerConfig{
		HTTPAddr:       httpAddr,
		HTTPSAddr:      httpsAddr,
		AllowHTTP:      cfg.IsHTTPAllowed(),
		GetCertificate: certStore.GetCertificate,
		Handler:        apiHandler,
		OnServerError: func(proto string, sErr error) {
			apiStateMu.Lock()
			apiRunning = false
			apiErrMsg = fmt.Sprintf("%s: %v", strings.ToUpper(proto), sErr)
			apiStateMu.Unlock()
			tray.SetErrorState(sErr.Error())
		},
		Logger: logger,
	})
	if err != nil {
		cancel()
		handlePortInUse(cfg.Port, config.DefaultHTTPSPort, err, logger)
		return
	}

	var pairServer *pairing.Server
	var shutdownOnce sync.Once
	headlessQuitCh := make(chan struct{})
	var quitChOnce sync.Once
	signalHeadlessQuit := func() {
		quitChOnce.Do(func() { close(headlessQuitCh) })
	}
	shutdownAll := func() {
		shutdownOnce.Do(func() {
			logger.Info("shutting down servers")
			shutCtx, shutCancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer shutCancel()
			_ = runningServers.Shutdown(shutCtx)
			if pairServer != nil {
				_ = pairServer.Shutdown(shutCtx)
			}
			cancel()
		})
	}

	diagChecker := diagnostics.NewChecker(cfg.MAC, logger)

	pairServer = pairing.NewServer(pairing.Options{
		InfoProvider: func() pairing.Info {
			return pairing.Info{
				V:          2,
				APIKey:     keyStore.Get(),
				MAC:        resolveMAC(),
				Hostname:   hostname,
				CertSHA256: certStore.Fingerprint(),
			}
		},
		StatusProvider: func() pairing.Status {
			apiStateMu.RLock()
			running := apiRunning
			errMsg := apiErrMsg
			apiStateMu.RUnlock()

			lastSeen, lastIP := phoneTracker.Last()
			var seenPtr *string
			if !lastSeen.IsZero() {
				s := lastSeen.UTC().Format(time.RFC3339)
				seenPtr = &s
			}
			return pairing.Status{
				APIRunning:    running,
				Port:          config.DefaultHTTPSPort,
				Error:         errMsg,
				LastPhoneSeen: seenPtr,
				LastPhoneIP:   lastIP,
			}
		},
		DiagChecker: diagChecker,
		DiagFixer: func(fctx context.Context, id string) error {
			return diagnostics.LaunchElevatedFix(fctx, id, logger)
		},
		OnDiagUpdated: func(rep diagnostics.Report) {
			if rep.Supported {
				tray.SetWarningCount(rep.FailCount)
			}
		},
		OnRegenKey: func(_ context.Context) (string, error) {
			updated, regenErr := config.RegenerateAPIKey(cfgPath)
			if regenErr != nil {
				if errors.Is(regenErr, os.ErrPermission) {
					if uacErr := admin.LaunchElevatedRegenKey(logger); uacErr != nil {
						return "", uacErr
					}
					if _, rErr := keyStore.ReloadFromFile(cfgPath); rErr != nil {
						return "", fmt.Errorf("reload regenerated config: %w", rErr)
					}
					return keyStore.Get(), nil
				}
				return "", regenErr
			}
			keyStore.Set(updated.APIKey)
			logger.Info("API Key 已重新產生", "time", time.Now().Format(time.RFC3339))
			return updated.APIKey, nil
		},
		OnReloadKey: func() error {
			changed, rErr := keyStore.ReloadFromFile(cfgPath)
			if rErr != nil {
				return rErr
			}
			if changed {
				logger.Info("已即時套用重新產生的 API Key", "time", time.Now().Format(time.RFC3339))
			}
			return nil
		},
		OnRegenCert: func(_ context.Context) (string, error) {
			userSID := tlscert.CurrentUserSIDString()
			updated, regenErr := tlscert.Regenerate(certPath, keyPath, userSID)
			if regenErr != nil {
				if errors.Is(regenErr, os.ErrPermission) {
					if uacErr := admin.LaunchElevatedRegenCert(userSID, logger); uacErr != nil {
						return "", uacErr
					}
					if _, rErr := certStore.ReloadFromFiles(certPath, keyPath); rErr != nil {
						return "", fmt.Errorf("reload regenerated cert: %w", rErr)
					}
					return certStore.Fingerprint(), nil
				}
				return "", regenErr
			}
			certStore.Set(updated)
			logger.Info("HTTPS 憑證已重新產生", "time", time.Now().Format(time.RFC3339), "fingerprint", tlscert.ShortFingerprint(updated.Fingerprint))
			return updated.Fingerprint, nil
		},
		OnReloadCert: func() error {
			changed, rErr := certStore.ReloadFromFiles(certPath, keyPath)
			if rErr != nil {
				return rErr
			}
			if changed {
				logger.Info("已即時套用重新產生的 HTTPS 憑證", "time", time.Now().Format(time.RFC3339), "fingerprint", tlscert.ShortFingerprint(certStore.Fingerprint()))
			}
			return nil
		},
		OnQuit: func() {
			logger.Info("received loopback /quit request; shutting down")
			shutdownAll()
			if runHeadless {
				signalHeadlessQuit()
			} else {
				tray.Quit()
			}
		},
		Logger: logger,
	})

	initialErr := ""
	if pErr := pairServer.Start(); pErr != nil {
		logger.Warn("pairing server failed to start", "err", pErr)
		initialErr = fmt.Sprintf("配對頁 47802 啟動失敗：%v", pErr)
	} else {
		logger.Info("pairing server listening", "addr", pairing.ListenAddr)
		if openPairOnStart && !runHeadless {
			if oErr := tray.OpenURL(pairing.PairURL + "?first=1"); oErr != nil {
				logger.Warn("failed to auto-open pairing page on first install", "err", oErr)
			}
		}
	}

	// Run WOL diagnostics once on startup (no periodic WMI polling) to update tray tooltip count.
	go func() {
		rep := diagChecker.Run(ctx)
		if rep.Supported {
			tray.SetWarningCount(rep.FailCount)
			logger.Info("startup WOL diagnostics completed", "failCount", rep.FailCount, "adapter", rep.AdapterName)
		}
	}()

	if runHeadless {
		logger.Info("running in headless mode (press Ctrl+C or send SIGTERM to stop)")
		sigCh := make(chan os.Signal, 1)
		signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
		select {
		case sig := <-sigCh:
			logger.Info("received termination signal", "signal", sig.String())
		case <-headlessQuitCh:
		}
		signal.Stop(sigCh)
		shutdownAll()
		return
	}

	tray.Run(tray.Options{
		Port:         config.DefaultHTTPSPort,
		PairURL:      pairing.PairURL,
		RegenURL:     pairing.RegenURL,
		DiagURL:      pairing.DiagURL,
		LogDir:       logDir,
		InitialError: initialErr,
		OnShutdown:   shutdownAll,
		Logger:       logger,
	})
	shutdownAll()
}

func dispatchSubcommand(args []string, logger *slog.Logger) (bool, int) {
	if len(args) == 0 {
		return false, 0
	}

	cmd := strings.ToLower(strings.TrimSpace(args[0]))
	switch cmd {
	case "--open-pair", "--headless":
		// Runtime flags (not one-shot subcommands); continue normal startup.
		return false, 0

	case "--pair-qr":
		if err := printTerminalPairQR(); err != nil {
			logger.Error("subcommand --pair-qr failed", "err", err)
			fmt.Fprintln(os.Stderr, err)
			return true, 1
		}
		return true, 0

	case "--check", "--diagnostics", "--wol-check":
		return true, runTerminalCheck(logger)

	case "--version":
		fmt.Println(version.Clean(version.Version))
		return true, 0

	case "--init-config":
		keyReaderSID := parseFlagValue(args[1:], "--key-reader-sid")
		logger.Info("running subcommand", "cmd", "--init-config", "version", version.Clean(version.Version))
		if err := admin.RunInitConfig(keyReaderSID, logger); err != nil {
			logger.Error("subcommand --init-config failed", "err", err)
			fmt.Fprintln(os.Stderr, err)
			return true, 1
		}
		return true, 0

	case "--cleanup-legacy":
		installDir := ""
		if len(args) >= 2 && !strings.HasPrefix(args[1], "-") {
			installDir = args[1]
		}
		logger.Info("running subcommand", "cmd", "--cleanup-legacy", "installDir", installDir)
		if err := admin.RunCleanupLegacy(installDir, logger); err != nil {
			logger.Error("subcommand --cleanup-legacy failed", "err", err)
			fmt.Fprintln(os.Stderr, err)
			return true, 1
		}
		return true, 0

	case "--firewall":
		if len(args) < 2 {
			err := errors.New("用法：rouse-host.exe --firewall <add|remove>")
			logger.Error("subcommand --firewall failed", "err", err)
			fmt.Fprintln(os.Stderr, err)
			return true, 1
		}
		action := strings.ToLower(strings.TrimSpace(args[1]))
		programPath := ""
		if len(args) >= 3 && !strings.HasPrefix(args[2], "-") {
			programPath = args[2]
		}
		logger.Info("running subcommand", "cmd", "--firewall", "action", action, "program", programPath)
		if err := admin.RunFirewall(action, programPath, logger); err != nil {
			logger.Error("subcommand --firewall failed", "action", action, "err", err)
			fmt.Fprintln(os.Stderr, err)
			return true, 1
		}
		return true, 0

	case "--quit":
		logger.Info("running subcommand", "cmd", "--quit")
		if err := admin.RunQuit(pairing.QuitURL, logger); err != nil {
			logger.Error("subcommand --quit failed", "err", err)
			fmt.Fprintln(os.Stderr, err)
			return true, 1
		}
		return true, 0

	case "--regen-key":
		cfgPath := config.EffectiveConfigPath()
		logger.Info("running subcommand", "cmd", "--regen-key")
		if _, err := config.RegenerateAPIKey(cfgPath); err != nil {
			logger.Error("subcommand --regen-key failed", "err", err)
			fmt.Fprintln(os.Stderr, err)
			return true, 1
		}
		logger.Info("API Key 已重新產生", "time", time.Now().Format(time.RFC3339))
		if admin.NotifyReloadKey(pairing.ReloadKeyURL, logger) {
			fmt.Println("API Key 已重新產生（執行中的 Rouse Host 已即時套用）")
		} else {
			fmt.Println("API Key 已重新產生（Rouse Host 目前未執行，將於下次啟動時套用）")
		}
		return true, 0

	case "--regen-cert":
		certPath := tlscert.DefaultCertPath()
		keyPath := tlscert.DefaultKeyPath()
		keyReaderSID := parseFlagValue(args[1:], "--key-reader-sid")
		logger.Info("running subcommand", "cmd", "--regen-cert")
		bundle, err := tlscert.Regenerate(certPath, keyPath, keyReaderSID)
		if err != nil {
			logger.Error("subcommand --regen-cert failed", "err", err)
			fmt.Fprintln(os.Stderr, err)
			return true, 1
		}
		logger.Info("HTTPS 憑證已重新產生", "time", time.Now().Format(time.RFC3339), "fingerprint", tlscert.ShortFingerprint(bundle.Fingerprint))
		if admin.NotifyReloadCert(pairing.ReloadCertURL, logger) {
			fmt.Println("HTTPS 憑證已重新產生（執行中的 Rouse Host 已即時套用）")
		} else {
			fmt.Println("HTTPS 憑證已重新產生（Rouse Host 目前未執行，將於下次啟動時套用）")
		}
		return true, 0

	case "--fix":
		if len(args) < 2 {
			err := errors.New("用法：rouse-host --fix <id|all>")
			logger.Error("subcommand --fix failed", "err", err)
			fmt.Fprintln(os.Stderr, err)
			return true, 1
		}
		fixID := strings.TrimSpace(args[1])
		cfgMAC := ""
		if cfg, err := config.LoadReadOnly(config.EffectiveConfigPath()); err == nil {
			cfgMAC = cfg.MAC
		}
		logger.Info("running subcommand", "cmd", "--fix", "id", fixID)
		if err := diagnostics.RunFix(context.Background(), fixID, cfgMAC, logger); err != nil {
			logger.Error("subcommand --fix failed", "id", fixID, "err", err)
			fmt.Fprintln(os.Stderr, err)
			return true, 1
		}
		return true, 0

	default:
		err := fmt.Errorf("未知的指令參數：%s", args[0])
		logger.Error("unknown CLI argument", "arg", args[0])
		fmt.Fprintln(os.Stderr, err)
		return true, 1
	}
}

func hasFlag(args []string, target string) bool {
	for _, a := range args {
		if strings.EqualFold(strings.TrimSpace(a), target) {
			return true
		}
	}
	return false
}

func parseFlagValue(args []string, flagName string) string {
	for i := 0; i < len(args); i++ {
		a := strings.TrimSpace(args[i])
		if strings.EqualFold(a, flagName) && i+1 < len(args) {
			return strings.TrimSpace(args[i+1])
		}
		prefix := flagName + "="
		if len(a) > len(prefix) && strings.EqualFold(a[:len(prefix)], prefix) {
			return strings.TrimSpace(a[len(prefix):])
		}
	}
	return ""
}

func stripFlagWithValue(args []string, flagName string) []string {
	out := make([]string, 0, len(args))
	prefix := flagName + "="
	for i := 0; i < len(args); i++ {
		a := strings.TrimSpace(args[i])
		if strings.EqualFold(a, flagName) {
			if i+1 < len(args) {
				i++
			}
			continue
		}
		if len(a) > len(prefix) && strings.EqualFold(a[:len(prefix)], prefix) {
			continue
		}
		out = append(out, args[i])
	}
	return out
}

func printTerminalPairQR() error {
	cfgPath := config.EffectiveConfigPath()
	cfg, err := config.LoadReadOnly(cfgPath)
	if err != nil {
		return fmt.Errorf("無法讀取設定檔 %s（請先執行 --init-config 或啟動 Rouse Host）：%w", cfgPath, err)
	}
	certPath := tlscert.DefaultCertPath()
	fingerprint, err := tlscert.LoadCertFingerprint(certPath)
	if err != nil {
		return fmt.Errorf("無法讀取 HTTPS 憑證 %s（請先執行 --init-config 或啟動 Rouse Host）：%w", certPath, err)
	}
	hostname, _ := os.Hostname()
	mac := ""
	if info, mErr := netinfo.ResolvePrimary(cfg.MAC); mErr == nil {
		mac = info.MAC
	}
	payload, err := json.Marshal(pairing.Info{
		V:          2,
		APIKey:     cfg.APIKey,
		MAC:        mac,
		Hostname:   hostname,
		CertSHA256: fingerprint,
	})
	if err != nil {
		return fmt.Errorf("編碼配對資訊失敗：%w", err)
	}
	qr, err := qrcode.New(string(payload), qrcode.Medium)
	if err != nil {
		return fmt.Errorf("產生 QR Code 失敗：%w", err)
	}

	fmt.Println("========================================")
	fmt.Println("  Rouse Host 手機配對 QR Code (HTTPS)")
	fmt.Println("========================================")
	fmt.Print(qr.ToSmallString(false))
	fmt.Printf("主機名稱：%s\n", hostname)
	fmt.Printf("MAC 位址：%s\n", mac)
	fmt.Printf("HTTPS 埠：%d\n", config.DefaultHTTPSPort)
	fmt.Printf("設定檔案：%s\n", cfgPath)
	fmt.Printf("本機配對：%s\n", pairing.PairURL)
	return nil
}

func runTerminalCheck(logger *slog.Logger) int {
	cfgPath := config.EffectiveConfigPath()
	cfg, cfgErr := config.LoadReadOnly(cfgPath)
	certPath := tlscert.DefaultCertPath()
	fp, certErr := tlscert.LoadCertFingerprint(certPath)

	fmt.Println("========================================")
	fmt.Println("  Rouse Host 執行與設定摘要")
	fmt.Println("========================================")
	fmt.Printf("版本編號：%s\n", version.Clean(version.Version))
	fmt.Printf("設定檔案：%s", cfgPath)
	if cfgErr != nil {
		fmt.Printf("（無法讀取：%v）\n", cfgErr)
	} else {
		fmt.Printf("（正常；HTTP %d：%v，HTTPS %d：開啟）\n",
			cfg.Port,
			map[bool]string{true: "開啟", false: "關閉"}[cfg.IsHTTPAllowed()],
			config.DefaultHTTPSPort,
		)
	}

	fmt.Printf("HTTPS 憑證：%s", certPath)
	if certErr != nil {
		fmt.Printf("（無法讀取：%v）\n", certErr)
	} else {
		fmt.Printf("（正常，指紋 %s）\n", tlscert.ShortFingerprint(fp))
	}

	httpPort := config.DefaultPort
	cfgMAC := ""
	if cfgErr == nil {
		httpPort = cfg.Port
		cfgMAC = cfg.MAC
	}
	if isRouseHostRunning(httpPort) {
		fmt.Printf("服務狀態：執行中（HTTPS %d / 本機配對 %s）\n", config.DefaultHTTPSPort, pairing.PairURL)
	} else {
		fmt.Println("服務狀態：未執行（可檢查 systemctl status rouse-host）")
	}
	fmt.Println()

	checker := diagnostics.NewChecker(cfgMAC, logger)
	rep := checker.Run(context.Background())
	fmt.Print(diagnostics.FormatTerminalReport(rep))
	if rep.FailCount > 0 {
		return 1
	}
	return 0
}

func handlePortInUse(httpPort, httpsPort int, listenErr error, logger *slog.Logger) {
	if isRouseHostRunning(httpPort) {
		logger.Info("Rouse Host is already running; opening pairing page", "httpPort", httpPort, "httpsPort", httpsPort)
		_ = tray.OpenURL(pairing.PairURL)
		os.Exit(0)
	}

	msg := fmt.Sprintf("port %d 或 %d 被其他程式占用（%v）", httpsPort, httpPort, listenErr)
	logger.Error(msg)
	tray.ShowWarning("Rouse Host", msg)
	os.Exit(1)
}

func isRouseHostRunning(httpPort int) bool {
	client := &http.Client{Timeout: 1500 * time.Millisecond}

	// Check loopback pairing /status first (works even when allow_http=false)
	if resp, err := client.Get("http://127.0.0.1:47802/status"); err == nil {
		defer resp.Body.Close()
		if resp.StatusCode == http.StatusOK {
			return true
		}
	}

	resp, err := client.Get(fmt.Sprintf("http://127.0.0.1:%d/health", httpPort))
	if err != nil {
		return false
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return false
	}
	var h api.HealthResponse
	if err := json.NewDecoder(resp.Body).Decode(&h); err != nil {
		return false
	}
	return h.Hostname != ""
}
