//go:build windows

package autostart

import (
	"errors"
	"fmt"
	"os"

	"golang.org/x/sys/windows/registry"
)

const (
	runKeyPath             = `SOFTWARE\Microsoft\Windows\CurrentVersion\Run`
	startupApprovedKeyPath = `SOFTWARE\Microsoft\Windows\CurrentVersion\Explorer\StartupApproved\Run`
	valueName              = "RouseHost"
)

var (
	approvedEnabledBytes  = []byte{0x02, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00}
	approvedDisabledBytes = []byte{0x03, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00}
)

// IsEnabled checks whether Rouse Host is registered to start at logon (HKLM or HKCU Run)
// and not disabled in HKCU StartupApproved\Run (consistent with Task Manager Startup Apps).
func IsEnabled() (bool, error) {
	if !hasRunEntry(registry.LOCAL_MACHINE) && !hasRunEntry(registry.CURRENT_USER) {
		return false, nil
	}

	k, err := registry.OpenKey(registry.CURRENT_USER, startupApprovedKeyPath, registry.QUERY_VALUE)
	if err != nil {
		if errors.Is(err, registry.ErrNotExist) {
			return true, nil
		}
		return true, nil
	}
	defer k.Close()

	raw, _, err := k.GetBinaryValue(valueName)
	if err != nil {
		if errors.Is(err, registry.ErrNotExist) {
			return true, nil
		}
		return true, nil
	}
	if len(raw) == 0 {
		return true, nil
	}
	// Windows StartupApproved: even status byte (0x02 / 0x06) = enabled; odd (0x03 / 0x07) = disabled.
	return raw[0]%2 == 0, nil
}

// SetEnabled controls autostart for the current user via HKCU StartupApproved\Run.
// If no HKLM Run entry exists (e.g. standalone run without install.ps1), falls back to HKCU Run when enabling.
func SetEnabled(enabled bool) error {
	if enabled && !hasRunEntry(registry.LOCAL_MACHINE) && !hasRunEntry(registry.CURRENT_USER) {
		exe, err := os.Executable()
		if err != nil {
			return fmt.Errorf("resolve executable: %w", err)
		}
		runKey, _, err := registry.CreateKey(registry.CURRENT_USER, runKeyPath, registry.SET_VALUE)
		if err != nil {
			return fmt.Errorf("open HKCU Run: %w", err)
		}
		setErr := runKey.SetStringValue(valueName, fmt.Sprintf(`"%s"`, exe))
		runKey.Close()
		if setErr != nil {
			return fmt.Errorf("write HKCU Run: %w", setErr)
		}
	}

	k, _, err := registry.CreateKey(registry.CURRENT_USER, startupApprovedKeyPath, registry.SET_VALUE)
	if err != nil {
		return fmt.Errorf("open StartupApproved\\Run: %w", err)
	}
	defer k.Close()

	val := approvedDisabledBytes
	if enabled {
		val = approvedEnabledBytes
	}
	return k.SetBinaryValue(valueName, val)
}

func hasRunEntry(root registry.Key) bool {
	k, err := registry.OpenKey(root, runKeyPath, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	_, _, err = k.GetStringValue(valueName)
	return err == nil
}
