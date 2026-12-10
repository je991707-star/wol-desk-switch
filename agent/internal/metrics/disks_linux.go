//go:build linux

package metrics

import (
	"context"

	"github.com/shirou/gopsutil/v4/disk"
)

func collectFixedDisks(ctx context.Context) ([]DiskMetrics, error) {
	parts, err := disk.PartitionsWithContext(ctx, false)
	if err != nil {
		return nil, err
	}

	candidates := make([]linuxMountCandidate, 0, len(parts))
	for _, p := range parts {
		candidates = append(candidates, linuxMountCandidate{
			Device:     p.Device,
			Mountpoint: p.Mountpoint,
			Fstype:     p.Fstype,
		})
	}

	selected := filterAndDedupeLinuxMounts(candidates)
	const bytesPerGB = 1024.0 * 1024.0 * 1024.0
	var out []DiskMetrics

	for _, m := range selected {
		usage, err := disk.UsageWithContext(ctx, m.Mountpoint)
		if err != nil || usage == nil || usage.Total == 0 {
			continue
		}
		out = append(out, DiskMetrics{
			Name:    m.Mountpoint,
			UsedGB:  round1(float64(usage.Used) / bytesPerGB),
			TotalGB: round1(float64(usage.Total) / bytesPerGB),
		})
	}
	return out, nil
}
