//go:build windows

package diagnostics

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"runtime"
	"strings"
	"syscall"
	"unsafe"

	"github.com/go-ole/go-ole"
	"github.com/go-ole/go-ole/oleutil"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	"rouse-host/internal/admin"
)

var (
	shell32DLL          = windows.NewLazySystemDLL("shell32.dll")
	procShellExecuteExW = shell32DLL.NewProc("ShellExecuteExW")
)

const (
	seeMaskNoCloseProcess = 0x00000040
	seeMaskFlagNoUI       = 0x00000400
	swHide                = 0
	errCancelledCode      = 1223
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

// LaunchElevatedFix spawns the current rouse-host.exe with `--fix <id>` using Win32 ShellExecuteExW ("runas")
// to trigger UAC, waits for completion, and returns ErrCancelled if the user clicked "No".
func LaunchElevatedFix(_ context.Context, id string, logger *slog.Logger) error {
	if logger == nil {
		logger = slog.Default()
	}
	id = strings.TrimSpace(id)
	if !IsValidFixID(id) {
		return fmt.Errorf("%w: %s", ErrInvalidFixID, id)
	}

	exePath, err := os.Executable()
	if err != nil {
		return fmt.Errorf("resolve executable path: %w", err)
	}

	verbPtr, _ := windows.UTF16PtrFromString("runas")
	filePtr, _ := windows.UTF16PtrFromString(exePath)
	paramsPtr, _ := windows.UTF16PtrFromString("--fix " + id)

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
			logger.Info("diagnostics: user cancelled UAC prompt", "id", id)
			return ErrCancelled
		}
		return fmt.Errorf("ShellExecuteExW(runas) failed: %w", callErr)
	}

	if sei.hProcess != 0 {
		defer windows.CloseHandle(sei.hProcess)
		waitRes, waitErr := windows.WaitForSingleObject(sei.hProcess, 60_000)
		if waitErr != nil {
			return fmt.Errorf("wait elevated fix process: %w", waitErr)
		}
		if waitRes == uint32(windows.WAIT_TIMEOUT) {
			return errors.New("修正程序執行逾時")
		}
		var exitCode uint32
		if err := windows.GetExitCodeProcess(sei.hProcess, &exitCode); err != nil {
			return fmt.Errorf("get elevated fix exit code: %w", err)
		}
		if exitCode != 0 {
			return fmt.Errorf("修正失敗（錯誤代碼 %d），詳情請見日誌", exitCode)
		}
	}

	return nil
}

// RunFix executes one fixable item (or "all") in-process. Requires Administrator privileges;
// never triggers UAC itself.
func RunFix(ctx context.Context, id string, configuredMAC string, logger *slog.Logger) error {
	if logger == nil {
		logger = slog.Default()
	}
	if !admin.IsElevated() {
		return admin.ErrAdminRequired
	}
	id = strings.TrimSpace(id)
	if !IsValidFixID(id) {
		return fmt.Errorf("%w: %s", ErrInvalidFixID, id)
	}

	checker := NewChecker(configuredMAC, logger)
	var targetIDs []string
	if id == "all" {
		rep := checker.Run(ctx)
		for _, it := range rep.Items {
			if it.Status == StatusFail && it.Fixable {
				targetIDs = append(targetIDs, it.ID)
			}
		}
		if len(targetIDs) == 0 {
			logger.Info("diagnostics --fix all: no fixable failed items")
			return nil
		}
	} else {
		targetIDs = []string{id}
	}

	sel, selErr := selectTargetAdapter(configuredMAC, logger)
	needAdapterRestart := false
	var firstErr error

	for _, itemID := range targetIDs {
		var err error
		switch itemID {
		case IDFastStartup:
			err = fixFastStartup(logger)
		case IDWakeEnabled:
			if selErr != nil || sel.target == nil {
				err = errors.New("找不到目標有線網卡")
			} else {
				err = fixWmiWakeProperty("MSPower_DeviceWakeEnable", "Enable", sel.target.PNPDeviceID, true, logger)
			}
		case IDMagicOnly:
			if selErr != nil || sel.target == nil {
				err = errors.New("找不到目標有線網卡")
			} else {
				err = fixWmiWakeProperty("MSNdis_DeviceWakeOnMagicPacketOnly", "EnableWakeOnMagicPacketOnly", sel.target.PNPDeviceID, true, logger)
			}
		case IDWolMagic, IDWolShutdown, IDEEE:
			if selErr != nil || sel.target == nil {
				err = errors.New("找不到目標有線網卡")
			} else {
				changed, fErr := fixAdapterAdvancedProp(sel.target, itemID, logger)
				err = fErr
				if changed {
					needAdapterRestart = true
				}
			}
		case IDNetProfile:
			err = fixNetProfilePrivate(sel, logger)
		case IDFirewall:
			exePath, _ := os.Executable()
			err = admin.RunFirewall("add", exePath, logger)
		case IDFirewallHTTPS:
			exePath, _ := os.Executable()
			err = admin.RunFirewallHTTPS("add", exePath, logger)
		}

		if err != nil {
			logger.Error("diagnostics fix item failed", "id", itemID, "err", err)
			if firstErr == nil {
				firstErr = fmt.Errorf("%s: %w", itemID, err)
			}
		} else {
			logger.Info("diagnostics fix item succeeded", "id", itemID)
		}
	}

	// Restart NIC once after updating any advanced registry properties so the driver applies them.
	if needAdapterRestart && sel.target != nil {
		if rErr := restartNetAdapter(sel.target.Name, logger); rErr != nil {
			logger.Error("restart network adapter failed", "adapter", sel.target.Name, "err", rErr)
			if firstErr == nil {
				firstErr = fmt.Errorf("重啟網卡失敗: %w", rErr)
			}
		}
	}

	return firstErr
}

func fixFastStartup(logger *slog.Logger) error {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, powerRegKeyPath, registry.SET_VALUE)
	if err != nil {
		return fmt.Errorf("open Power registry key: %w", err)
	}
	defer k.Close()
	if err := k.SetDWordValue("HiberbootEnabled", 0); err != nil {
		return fmt.Errorf("set HiberbootEnabled=0: %w", err)
	}
	logger.Info("disabled Windows Fast Startup (HiberbootEnabled=0)")
	return nil
}

func fixAdapterAdvancedProp(target *wmiNetAdapter, checkID string, logger *slog.Logger) (bool, error) {
	rule, ok := AdvancedPropertyRules[checkID]
	if !ok {
		return false, fmt.Errorf("unknown property rule %s", checkID)
	}
	subkeyPath, err := findAdapterRegistrySubkey(target.DeviceID)
	if err != nil {
		return false, err
	}
	props, err := readAdapterPropsFromRegistry(subkeyPath)
	if err != nil {
		return false, err
	}
	matched := MatchProperties(rule, props)
	if len(matched) == 0 {
		if checkID == IDWolShutdown || checkID == IDEEE {
			return false, nil
		}
		return false, fmt.Errorf("網卡 %s 找不到 %s 進階屬性", target.Name, checkID)
	}

	sk, err := registry.OpenKey(registry.LOCAL_MACHINE, subkeyPath, registry.SET_VALUE)
	if err != nil {
		return false, fmt.Errorf("open NIC registry key %s: %w", subkeyPath, err)
	}
	defer sk.Close()

	changed := false
	for _, p := range matched {
		if err := sk.SetStringValue(p.Keyword, rule.DesiredValue); err != nil {
			return changed, fmt.Errorf("set %s=%s: %w", p.Keyword, rule.DesiredValue, err)
		}
		changed = true
		logger.Info("updated NIC advanced property", "adapter", target.Name, "keyword", p.Keyword, "value", rule.DesiredValue)
	}
	return changed, nil
}

func withWbemServices(namespace string, fn func(svc *ole.IDispatch) error) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	coErr := ole.CoInitializeEx(0, ole.COINIT_MULTITHREADED)
	if coErr == nil {
		defer ole.CoUninitialize()
	}

	unknown, err := oleutil.CreateObject("WbemScripting.SWbemLocator")
	if err != nil {
		return fmt.Errorf("create SWbemLocator: %w", err)
	}
	defer unknown.Release()

	locator, err := unknown.QueryInterface(ole.IID_IDispatch)
	if err != nil {
		return fmt.Errorf("query SWbemLocator IDispatch: %w", err)
	}
	defer locator.Release()

	svcVar, err := oleutil.CallMethod(locator, "ConnectServer", "", namespace)
	if err != nil {
		return fmt.Errorf("ConnectServer(%s): %w", namespace, err)
	}
	svc := svcVar.ToIDispatch()
	if svc == nil {
		return fmt.Errorf("ConnectServer(%s) returned nil", namespace)
	}
	defer svc.Release()

	return fn(svc)
}

func fixWmiWakeProperty(wmiClass, propName, pnpDeviceID string, enable bool, logger *slog.Logger) error {
	prefix := strings.ToLower(strings.TrimSpace(pnpDeviceID))
	if prefix == "" {
		return errors.New("empty PNPDeviceID")
	}

	return withWbemServices(`root\wmi`, func(svc *ole.IDispatch) error {
		q := fmt.Sprintf("SELECT * FROM %s", wmiClass)
		resVar, err := oleutil.CallMethod(svc, "ExecQuery", q)
		if err != nil {
			return fmt.Errorf("ExecQuery %s: %w", wmiClass, err)
		}
		resDisp := resVar.ToIDispatch()
		if resDisp == nil {
			return fmt.Errorf("ExecQuery %s returned nil", wmiClass)
		}
		defer resDisp.Release()

		found := false
		var putErr error
		err = oleutil.ForEach(resDisp, func(v *ole.VARIANT) error {
			item := v.ToIDispatch()
			if item == nil {
				return nil
			}
			defer item.Release()

			instVar, iErr := oleutil.GetProperty(item, "InstanceName")
			if iErr != nil {
				return nil
			}
			instName := strings.ToLower(instVar.ToString())
			if !strings.HasPrefix(instName, prefix) {
				return nil
			}
			found = true
			if _, pErr := oleutil.PutProperty(item, propName, enable); pErr != nil {
				putErr = fmt.Errorf("set %s=%v on %s: %w", propName, enable, wmiClass, pErr)
				return putErr
			}
			if _, pErr := oleutil.CallMethod(item, "Put_"); pErr != nil {
				putErr = fmt.Errorf("Put_ on %s: %w", wmiClass, pErr)
				return putErr
			}
			logger.Info("updated WMI power property", "class", wmiClass, "prop", propName, "instance", instName, "enable", enable)
			return nil
		})
		if putErr != nil {
			return putErr
		}
		if err != nil {
			return err
		}
		if !found {
			return fmt.Errorf("WMI %s 中找不到對應網卡項目", wmiClass)
		}
		return nil
	})
}

func fixNetProfilePrivate(sel adapterSelection, logger *slog.Logger) error {
	var targetIdx uint32
	if sel.primary != nil {
		targetIdx = sel.primary.InterfaceIndex
	} else if sel.target != nil {
		targetIdx = sel.target.InterfaceIndex
	}

	return withWbemServices(`root\StandardCimv2`, func(svc *ole.IDispatch) error {
		resVar, err := oleutil.CallMethod(svc, "ExecQuery", "SELECT * FROM MSFT_NetConnectionProfile")
		if err != nil {
			return fmt.Errorf("ExecQuery MSFT_NetConnectionProfile: %w", err)
		}
		resDisp := resVar.ToIDispatch()
		if resDisp == nil {
			return errors.New("MSFT_NetConnectionProfile query returned nil")
		}
		defer resDisp.Release()

		updated := false
		var putErr error
		err = oleutil.ForEach(resDisp, func(v *ole.VARIANT) error {
			item := v.ToIDispatch()
			if item == nil {
				return nil
			}
			defer item.Release()

			idxVar, _ := oleutil.GetProperty(item, "InterfaceIndex")
			idx := uint32(idxVar.Val)
			if targetIdx != 0 && idx != targetIdx {
				return nil
			}
			if _, pErr := oleutil.PutProperty(item, "NetworkCategory", int32(1)); pErr != nil {
				putErr = fmt.Errorf("set NetworkCategory=1: %w", pErr)
				return putErr
			}
			if _, pErr := oleutil.CallMethod(item, "Put_"); pErr != nil {
				putErr = fmt.Errorf("Put_ MSFT_NetConnectionProfile: %w", pErr)
				return putErr
			}
			updated = true
			logger.Info("updated network profile to Private", "interfaceIndex", idx)
			return nil
		})
		if putErr != nil {
			return putErr
		}
		if err != nil {
			return err
		}
		if !updated {
			return errors.New("找不到對應的網路設定檔可更新")
		}
		return nil
	})
}

func restartNetAdapter(adapterName string, logger *slog.Logger) error {
	escaped := strings.ReplaceAll(adapterName, `'`, `''`)
	return withWbemServices(`root\StandardCimv2`, func(svc *ole.IDispatch) error {
		q := fmt.Sprintf("SELECT * FROM MSFT_NetAdapter WHERE Name = '%s'", escaped)
		resVar, err := oleutil.CallMethod(svc, "ExecQuery", q)
		if err != nil {
			return fmt.Errorf("ExecQuery MSFT_NetAdapter: %w", err)
		}
		resDisp := resVar.ToIDispatch()
		if resDisp == nil {
			return errors.New("MSFT_NetAdapter query returned nil")
		}
		defer resDisp.Release()

		restarted := false
		var callErr error
		err = oleutil.ForEach(resDisp, func(v *ole.VARIANT) error {
			item := v.ToIDispatch()
			if item == nil {
				return nil
			}
			defer item.Release()

			if _, cErr := oleutil.CallMethod(item, "Restart"); cErr != nil {
				// Fallback to Disable + Enable if Restart method is unavailable
				if _, dErr := oleutil.CallMethod(item, "Disable"); dErr != nil {
					callErr = fmt.Errorf("Restart/Disable adapter %s: %w", adapterName, cErr)
					return callErr
				}
				if _, eErr := oleutil.CallMethod(item, "Enable"); eErr != nil {
					callErr = fmt.Errorf("Enable adapter %s: %w", adapterName, eErr)
					return callErr
				}
			}
			restarted = true
			logger.Info("restarted network adapter to apply WOL settings", "adapter", adapterName)
			return nil
		})
		if callErr != nil {
			return callErr
		}
		if err != nil {
			return err
		}
		if !restarted {
			return fmt.Errorf("找不到網卡 %s 進行重啟", adapterName)
		}
		return nil
	})
}
