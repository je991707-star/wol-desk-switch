package tray

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"sync"
	"time"

	"fyne.io/systray"

	"rouse-host/internal/autostart"
)

const themePollInterval = 10 * time.Second

type Options struct {
	Port         int
	PairURL      string
	RegenURL     string
	DiagURL      string
	LogDir       string
	InitialError string
	OnShutdown   func()
	Logger       *slog.Logger
}

var (
	stateMu       sync.Mutex
	trayReady     bool
	trayPort      int
	trayErrText   string
	trayWarnCount int
	trayIsLight   bool
	themeStopCh   chan struct{}
	themeStopOne  sync.Once
)

func selectIcon(lightTaskbar bool, isErr bool) []byte {
	if lightTaskbar {
		if isErr {
			return iconLightErr
		}
		return iconLightOK
	}
	if isErr {
		return iconDarkErr
	}
	return iconDarkOK
}

func applyIconAndTooltipLocked() {
	if !trayReady {
		return
	}
	isErr := trayErrText != ""
	systray.SetIcon(selectIcon(trayIsLight, isErr))
	if isErr {
		systray.SetTooltip(fmt.Sprintf("Rouse Host：錯誤（%s）", trayErrText))
	} else if trayWarnCount > 0 {
		systray.SetTooltip(fmt.Sprintf("Rouse Host：執行中（port %d）（%d 項設定需要檢查）", trayPort, trayWarnCount))
	} else {
		systray.SetTooltip(fmt.Sprintf("Rouse Host：執行中（port %d）", trayPort))
	}
}

func Run(opts Options) {
	logger := opts.Logger
	if logger == nil {
		logger = slog.Default()
	}

	stateMu.Lock()
	trayPort = opts.Port
	trayErrText = opts.InitialError
	trayIsLight = isSystemLightTheme()
	themeStopCh = make(chan struct{})
	themeStopOne = sync.Once{}
	stateMu.Unlock()

	onReady := func() {
		stateMu.Lock()
		trayReady = true
		trayIsLight = isSystemLightTheme()
		applyIconAndTooltipLocked()
		stopCh := themeStopCh
		stateMu.Unlock()

		// Poll Windows taskbar theme every 10s to adapt icon contrast automatically.
		go func() {
			ticker := time.NewTicker(themePollInterval)
			defer ticker.Stop()
			for {
				select {
				case <-stopCh:
					return
				case <-ticker.C:
					light := isSystemLightTheme()
					stateMu.Lock()
					if light != trayIsLight {
						trayIsLight = light
						applyIconAndTooltipLocked()
						logger.Info("updated tray icon for taskbar theme change", "lightTheme", light)
					}
					stateMu.Unlock()
				}
			}
		}()

		regenURL := opts.RegenURL
		if regenURL == "" && opts.PairURL != "" {
			regenURL = opts.PairURL + "?regen=1"
		}
		diagURL := opts.DiagURL
		if diagURL == "" && opts.PairURL != "" {
			diagURL = opts.PairURL + "#diagnostics"
		}

		mPair := systray.AddMenuItem("顯示配對 QR Code", "在瀏覽器開啟本機配對頁面")
		mRegen := systray.AddMenuItem("重新產生 API Key", "開啟配對頁並確認重新產生 API Key")
		mDiag := systray.AddMenuItem("WOL 檢查", "檢查 Windows WOL 與手機連線設定")
		mLogs := systray.AddMenuItem("開啟日誌資料夾", "開啟 Rouse Host 日誌目錄")
		mAuto := systray.AddMenuItemCheckbox("開機時自動啟動", "登入時自動啟動 Rouse Host", false)

		enabled, err := autostart.IsEnabled()
		if err != nil {
			if errors.Is(err, autostart.ErrNotSupported) {
				mAuto.Disable()
			} else {
				logger.Warn("query autostart failed", "err", err)
			}
		} else if enabled {
			mAuto.Check()
		}

		systray.AddSeparator()
		mQuit := systray.AddMenuItem("結束", "關閉 Rouse Host")

		go func() {
			for {
				select {
				case <-stopCh:
					return
				case <-mPair.ClickedCh:
					if err := OpenURL(opts.PairURL); err != nil {
						logger.Warn("open pairing url failed", "err", err)
					}

				case <-mRegen.ClickedCh:
					if err := OpenURL(regenURL); err != nil {
						logger.Warn("open regen-key url failed", "err", err)
					}

				case <-mDiag.ClickedCh:
					if err := OpenURL(diagURL); err != nil {
						logger.Warn("open diagnostics url failed", "err", err)
					}

				case <-mLogs.ClickedCh:
					_ = os.MkdirAll(opts.LogDir, 0o755)
					if err := OpenFolder(opts.LogDir); err != nil {
						logger.Warn("open log folder failed", "err", err)
					}

				case <-mAuto.ClickedCh:
					target := !mAuto.Checked()
					if err := autostart.SetEnabled(target); err != nil {
						logger.Warn("toggle autostart failed", "enabled", target, "err", err)
						continue
					}
					if target {
						mAuto.Check()
					} else {
						mAuto.Uncheck()
					}

				case <-mQuit.ClickedCh:
					if !ConfirmExit() {
						continue
					}
					logger.Info("user confirmed exit from system tray")
					if opts.OnShutdown != nil {
						opts.OnShutdown()
					}
					systray.Quit()
					return
				}
			}
		}()
	}

	onExit := func() {
		stateMu.Lock()
		trayReady = false
		stopCh := themeStopCh
		stateMu.Unlock()
		if stopCh != nil {
			themeStopOne.Do(func() { close(stopCh) })
		}
		logger.Info("systray exited")
	}

	systray.Run(onReady, onExit)
}

func SetErrorState(reason string) {
	stateMu.Lock()
	trayErrText = reason
	applyIconAndTooltipLocked()
	stateMu.Unlock()
}

// SetWarningCount updates the tooltip suffix showing how many WOL settings need attention.
func SetWarningCount(count int) {
	if count < 0 {
		count = 0
	}
	stateMu.Lock()
	trayWarnCount = count
	applyIconAndTooltipLocked()
	stateMu.Unlock()
}

// Quit stops the system tray event loop cleanly.
func Quit() {
	systray.Quit()
}
