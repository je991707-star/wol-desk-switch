package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/shirou/gopsutil/v4/host"
	"gopkg.in/natefinch/lumberjack.v2"

	"wolagent/internal/api"
	"wolagent/internal/config"
	"wolagent/internal/metrics"
	"wolagent/internal/netinfo"
	"wolagent/internal/pairing"
	"wolagent/internal/power"
	"wolagent/internal/tray"
)

func main() {
	logDir := config.DefaultLogDir()
	_ = os.MkdirAll(logDir, 0o755)
	logWriter := &lumberjack.Logger{
		Filename:   filepath.Join(logDir, "wolagent.log"),
		MaxSize:    10, // MB
		MaxBackups: 7,
		MaxAge:     7, // days
		Compress:   false,
	}
	defer logWriter.Close()

	logger := slog.New(slog.NewTextHandler(logWriter, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	}))
	slog.SetDefault(logger)

	cfgPath := config.DefaultConfigPath()
	cfg, migrated, err := config.LoadOrInit(cfgPath, config.LegacyAppSettingsPath())
	if err != nil {
		logger.Error("load config failed", "path", cfgPath, "err", err)
		tray.ShowWarning("WolAgent 啟動失敗", fmt.Sprintf("無法讀取設定檔：%v", err))
		os.Exit(1)
	}
	if migrated {
		logger.Info("migrated legacy appsettings.json to config.json", "path", cfgPath)
	}

	listenAddr := fmt.Sprintf("0.0.0.0:%d", cfg.Port)
	ln, err := net.Listen("tcp", listenAddr)
	if err != nil {
		handlePortInUse(cfg.Port, logger)
		return
	}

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

	var apiStateMu sync.RWMutex
	apiRunning := true
	apiErrMsg := ""

	apiHandler := api.NewHandler(api.Dependencies{
		APIKey: cfg.APIKey,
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

	apiServer := &http.Server{
		Handler:           apiHandler,
		ReadHeaderTimeout: 5 * time.Second,
	}

	go func() {
		logger.Info("WolAgent HTTP API listening", "addr", listenAddr)
		if sErr := apiServer.Serve(ln); sErr != nil && !errors.Is(sErr, http.ErrServerClosed) {
			logger.Error("HTTP API server error", "err", sErr)
			apiStateMu.Lock()
			apiRunning = false
			apiErrMsg = sErr.Error()
			apiStateMu.Unlock()
			tray.SetErrorState(sErr.Error())
		}
	}()

	pairServer := pairing.NewServer(
		func() pairing.Info {
			return pairing.Info{
				APIKey:   cfg.APIKey,
				MAC:      resolveMAC(),
				Hostname: hostname,
			}
		},
		func() pairing.Status {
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
				Port:          cfg.Port,
				Error:         errMsg,
				LastPhoneSeen: seenPtr,
				LastPhoneIP:   lastIP,
			}
		},
		logger,
	)

	initialErr := ""
	if pErr := pairServer.Start(); pErr != nil {
		logger.Warn("pairing server failed to start", "err", pErr)
		initialErr = fmt.Sprintf("配對頁 47802 啟動失敗：%v", pErr)
	} else {
		logger.Info("pairing server listening", "addr", pairing.ListenAddr)
	}

	var shutdownOnce sync.Once
	shutdownAll := func() {
		shutdownOnce.Do(func() {
			logger.Info("shutting down servers")
			shutCtx, shutCancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer shutCancel()
			_ = apiServer.Shutdown(shutCtx)
			_ = pairServer.Shutdown(shutCtx)
			cancel()
		})
	}

	tray.Run(tray.Options{
		Port:         cfg.Port,
		PairURL:      pairing.PairURL,
		LogDir:       logDir,
		InitialError: initialErr,
		OnShutdown:   shutdownAll,
		Logger:       logger,
	})
	shutdownAll()
}

func handlePortInUse(port int, logger *slog.Logger) {
	if isWolAgentRunning(port) {
		logger.Info("WolAgent is already running; opening pairing page", "port", port)
		_ = tray.OpenURL(pairing.PairURL)
		os.Exit(0)
	}

	msg := fmt.Sprintf("port %d 被其他程式占用", port)
	logger.Error(msg)
	tray.ShowWarning("WolAgent", msg)
	os.Exit(1)
}

func isWolAgentRunning(port int) bool {
	client := &http.Client{Timeout: 1500 * time.Millisecond}
	resp, err := client.Get(fmt.Sprintf("http://127.0.0.1:%d/health", port))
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
