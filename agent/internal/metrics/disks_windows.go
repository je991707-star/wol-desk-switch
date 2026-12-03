//go:build windows

package metrics

import (
	"context"
	"fmt"

	"github.com/shirou/gopsutil/v4/disk"
	"golang.org/x/sys/windows"
)

func collectFixedDisks(ctx context.Context) ([]DiskMetrics, error) {
	mask, err := windows.GetLogicalDrives()
	if err != nil {
		return nil, fmt.Errorf("GetLogicalDrives: %w", err)
	}

	const bytesPerGB = 1024.0 * 1024.0 * 1024.0
	var out []DiskMetrics

	for i := uint32(0); i < 26; i++ {
		if mask&(1<<i) == 0 {
			continue
		}
		letter := rune('A' + i)
		root := fmt.Sprintf("%c:\\", letter)
		rootPtr, err := windows.UTF16PtrFromString(root)
		if err != nil {
			continue
		}
		if windows.GetDriveType(rootPtr) != windows.DRIVE_FIXED {
			continue
		}

		usage, err := disk.UsageWithContext(ctx, root)
		if err != nil || usage == nil || usage.Total == 0 {
			continue
		}

		out = append(out, DiskMetrics{
			Name:    fmt.Sprintf("%c:", letter),
			UsedGB:  round1(float64(usage.Used) / bytesPerGB),
			TotalGB: round1(float64(usage.Total) / bytesPerGB),
		})
	}

	return out, nil
}
