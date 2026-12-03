package tray

import (
	"errors"
	"fmt"
	"log/slog"
	"os"

	"fyne.io/systray"

	"wolagent/internal/autostart"
)

type Options struct {
	Port         int
	PairURL      string
	LogDir       string
	InitialError string
	OnShutdown   func()
	Logger       *slog.Logger
}

func Run(opts Options) {
	logger := opts.Logger
	if logger == nil {
		logger = slog.Default()
	}

	onReady := func() {
		if opts.InitialError != "" {
			systray.SetIcon(iconErr)
			systray.SetTooltip(fmt.Sprintf("WolAgent：錯誤（%s）", opts.InitialError))
		} else {
			systray.SetIcon(iconOK)
			systray.SetTooltip(fmt.Sprintf("WolAgent：執行中（port %d）", opts.Port))
		}

		mPair := systray.AddMenuItem("顯示配對 QR Code", "在瀏覽器開啟本機配對頁面")
		mLogs := systray.AddMenuItem("開啟日誌資料夾", "開啟 WolAgent 日誌目錄")
		mAuto := systray.AddMenuItemCheckbox("開機時自動啟動", "登入時自動啟動 WolAgent", false)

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
		mQuit := systray.AddMenuItem("結束", "關閉 WolAgent")

		go func() {
			for {
				select {
				case <-mPair.ClickedCh:
					if err := OpenURL(opts.PairURL); err != nil {
						logger.Warn("open pairing url failed", "err", err)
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
		logger.Info("systray exited")
	}

	systray.Run(onReady, onExit)
}

func SetErrorState(reason string) {
	systray.SetIcon(iconErr)
	systray.SetTooltip(fmt.Sprintf("WolAgent：錯誤（%s）", reason))
}
