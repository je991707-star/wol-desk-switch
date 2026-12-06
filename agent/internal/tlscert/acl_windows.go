//go:build windows

package tlscert

import (
	"fmt"
	"strings"

	"golang.org/x/sys/windows"
)

// CurrentUserSIDString returns the Windows SID string of the current process user, or empty on failure.
func CurrentUserSIDString() string {
	tu, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil || tu == nil || tu.User.Sid == nil {
		return ""
	}
	return tu.User.Sid.String()
}

// applyPrivateKeyACL sets a protected DACL (disabling inherited Users access from ProgramData)
// granting Full Control to SYSTEM and Administrators, and Read-Only access to the user running Rouse Host.
func applyPrivateKeyACL(path string, extraReaderSID string) error {
	systemSID, err := windows.CreateWellKnownSid(windows.WinLocalSystemSid)
	if err != nil {
		return fmt.Errorf("create SYSTEM sid: %w", err)
	}
	adminsSID, err := windows.CreateWellKnownSid(windows.WinBuiltinAdministratorsSid)
	if err != nil {
		return fmt.Errorf("create Administrators sid: %w", err)
	}

	entries := []windows.EXPLICIT_ACCESS{
		{
			AccessPermissions: windows.GENERIC_ALL,
			AccessMode:        windows.GRANT_ACCESS,
			Inheritance:       windows.NO_INHERITANCE,
			Trustee: windows.TRUSTEE{
				TrusteeForm:  windows.TRUSTEE_IS_SID,
				TrusteeType:  windows.TRUSTEE_IS_WELL_KNOWN_GROUP,
				TrusteeValue: windows.TrusteeValueFromSID(systemSID),
			},
		},
		{
			AccessPermissions: windows.GENERIC_ALL,
			AccessMode:        windows.GRANT_ACCESS,
			Inheritance:       windows.NO_INHERITANCE,
			Trustee: windows.TRUSTEE{
				TrusteeForm:  windows.TRUSTEE_IS_SID,
				TrusteeType:  windows.TRUSTEE_IS_ALIAS,
				TrusteeValue: windows.TrusteeValueFromSID(adminsSID),
			},
		},
	}

	seen := map[string]bool{
		systemSID.String(): true,
		adminsSID.String(): true,
	}

	addReaderSID := func(sid *windows.SID) {
		if sid == nil {
			return
		}
		s := sid.String()
		if seen[s] {
			return
		}
		seen[s] = true
		entries = append(entries, windows.EXPLICIT_ACCESS{
			AccessPermissions: windows.GENERIC_READ,
			AccessMode:        windows.GRANT_ACCESS,
			Inheritance:       windows.NO_INHERITANCE,
			Trustee: windows.TRUSTEE{
				TrusteeForm:  windows.TRUSTEE_IS_SID,
				TrusteeType:  windows.TRUSTEE_IS_USER,
				TrusteeValue: windows.TrusteeValueFromSID(sid),
			},
		})
	}

	// Grant read access to the current process user (covers standard user & UAC-elevated personal admin).
	if tu, tErr := windows.GetCurrentProcessToken().GetTokenUser(); tErr == nil && tu != nil {
		addReaderSID(tu.User.Sid)
	}

	// Also grant read access to an explicitly passed desktop user SID (e.g. Standard User triggering UAC).
	if extra := strings.TrimSpace(extraReaderSID); extra != "" {
		if sid, sErr := windows.StringToSid(extra); sErr == nil {
			addReaderSID(sid)
		}
	}

	dacl, err := windows.ACLFromEntries(entries, nil)
	if err != nil {
		return fmt.Errorf("build private key DACL: %w", err)
	}

	return windows.SetNamedSecurityInfo(
		path,
		windows.SE_FILE_OBJECT,
		windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION,
		nil,
		nil,
		dacl,
		nil,
	)
}
