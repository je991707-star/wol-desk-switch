//go:build !windows && !linux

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

	const bytesPerGB = 1024.0 * 1024.0 * 1024.0
	seen := make(map[string]struct{}, len(parts))
	var out []DiskMetrics

	for _, p := range parts {
		if _, dup := seen[p.Mountpoint]; dup {
			continue
		}
		seen[p.Mountpoint] = struct{}{}

		usage, err := disk.UsageWithContext(ctx, p.Mountpoint)
		if err != nil || usage == nil || usage.Total == 0 {
			continue
		}
		out = append(out, DiskMetrics{
			Name:    p.Mountpoint,
			UsedGB:  round1(float64(usage.Used) / bytesPerGB),
			TotalGB: round1(float64(usage.Total) / bytesPerGB),
		})
	}
	return out, nil
}
