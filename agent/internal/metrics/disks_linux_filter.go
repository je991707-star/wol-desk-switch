package metrics

import (
	"sort"
	"strings"
)

var linuxAllowedFSTypes = map[string]bool{
	"ext2":     true,
	"ext3":     true,
	"ext4":     true,
	"xfs":      true,
	"btrfs":    true,
	"zfs":      true,
	"f2fs":     true,
	"ntfs":     true,
	"ntfs3":    true,
	"fuseblk":  true,
	"vfat":     true,
	"exfat":    true,
	"jfs":      true,
	"reiserfs": true,
	"bcachefs": true,
}

type linuxMountCandidate struct {
	Device     string
	Mountpoint string
	Fstype     string
}

// shouldIncludeLinuxMount filters out virtual, snap, container, and EFI system mounts
// so only real user-relevant local storage volumes appear on the Android dashboard.
func shouldIncludeLinuxMount(device, mountpoint, fstype string) bool {
	fs := strings.ToLower(strings.TrimSpace(fstype))
	if !linuxAllowedFSTypes[fs] {
		return false
	}

	dev := strings.TrimSpace(device)
	if strings.HasPrefix(dev, "/dev/loop") {
		return false
	}

	mp := strings.TrimSpace(mountpoint)
	if mp == "" {
		return false
	}
	excludedPrefixes := []string{
		"/snap",
		"/boot/efi",
		"/var/lib/docker",
		"/var/lib/containers",
		"/run",
		"/proc",
		"/sys",
		"/dev",
		"/tmp",
	}
	for _, p := range excludedPrefixes {
		if mp == p || strings.HasPrefix(mp, p+"/") {
			return false
		}
	}
	return true
}

// filterAndDedupeLinuxMounts keeps valid physical mounts and deduplicates entries sharing
// the same backing block device (e.g. btrfs subvolumes), preferring the shortest mountpoint.
func filterAndDedupeLinuxMounts(candidates []linuxMountCandidate) []linuxMountCandidate {
	byDevice := make(map[string]linuxMountCandidate)
	var noDevice []linuxMountCandidate

	for _, c := range candidates {
		if !shouldIncludeLinuxMount(c.Device, c.Mountpoint, c.Fstype) {
			continue
		}
		dev := strings.TrimSpace(c.Device)
		if dev == "" {
			noDevice = append(noDevice, c)
			continue
		}
		prev, exists := byDevice[dev]
		if !exists || len(c.Mountpoint) < len(prev.Mountpoint) ||
			(len(c.Mountpoint) == len(prev.Mountpoint) && c.Mountpoint < prev.Mountpoint) {
			byDevice[dev] = c
		}
	}

	out := make([]linuxMountCandidate, 0, len(byDevice)+len(noDevice))
	for _, c := range byDevice {
		out = append(out, c)
	}
	out = append(out, noDevice...)
	sort.Slice(out, func(i, j int) bool {
		if out[i].Mountpoint == "/" {
			return true
		}
		if out[j].Mountpoint == "/" {
			return false
		}
		return out[i].Mountpoint < out[j].Mountpoint
	})
	return out
}
