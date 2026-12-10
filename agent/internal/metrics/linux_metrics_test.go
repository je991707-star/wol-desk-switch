package metrics

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFilterAndDedupeLinuxMounts(t *testing.T) {
	in := []linuxMountCandidate{
		{Device: "/dev/nvme0n1p2", Mountpoint: "/", Fstype: "btrfs"},
		{Device: "/dev/nvme0n1p2", Mountpoint: "/home", Fstype: "btrfs"},
		{Device: "/dev/nvme0n1p2", Mountpoint: "/var/log", Fstype: "btrfs"},
		{Device: "/dev/nvme0n1p1", Mountpoint: "/boot/efi", Fstype: "vfat"},
		{Device: "/dev/loop0", Mountpoint: "/snap/core22/1234", Fstype: "squashfs"},
		{Device: "tmpfs", Mountpoint: "/run/user/1000", Fstype: "tmpfs"},
		{Device: "overlay", Mountpoint: "/var/lib/docker/overlay2/abc/merged", Fstype: "overlay"},
		{Device: "/dev/sda1", Mountpoint: "/mnt/data", Fstype: "ext4"},
	}

	got := filterAndDedupeLinuxMounts(in)
	if len(got) != 2 {
		t.Fatalf("expected 2 filtered mounts, got %d: %+v", len(got), got)
	}
	if got[0].Mountpoint != "/" || got[1].Mountpoint != "/mnt/data" {
		t.Fatalf("unexpected filtered mounts: %+v", got)
	}
}

func TestParseNvidiaSmiCSV(t *testing.T) {
	raw := "NVIDIA GeForce RTX 4070, 34, 2456, 12282, 52\n"
	m := parseNvidiaSmiCSV(raw)
	if m == nil {
		t.Fatalf("expected non-nil GPUMetrics")
	}
	if m.Name == nil || *m.Name != "NVIDIA GeForce RTX 4070" {
		t.Fatalf("name=%v", m.Name)
	}
	if m.Usage == nil || *m.Usage != 34 {
		t.Fatalf("usage=%v", m.Usage)
	}
	if m.VramUsedMB == nil || *m.VramUsedMB != 2456 {
		t.Fatalf("vramUsed=%v", m.VramUsedMB)
	}
	if m.VramTotalMB == nil || *m.VramTotalMB != 12282 {
		t.Fatalf("vramTotal=%v", m.VramTotalMB)
	}
	if m.TempC == nil || *m.TempC != 52 {
		t.Fatalf("tempC=%v", m.TempC)
	}

	// Partial [N/A] values should cleanly become nil rather than failing
	partial := parseNvidiaSmiCSV("NVIDIA T400, [N/A], 512, 4096, [N/A]\n")
	if partial == nil || partial.Usage != nil || partial.TempC != nil || partial.VramUsedMB == nil || *partial.VramUsedMB != 512 {
		t.Fatalf("unexpected partial metrics: %+v", partial)
	}

	if parseNvidiaSmiCSV("") != nil {
		t.Fatalf("expected nil for empty output")
	}
}

func TestReadAMDGPUFromDRMRoot(t *testing.T) {
	root := t.TempDir()
	// Non-AMD card0 (Intel) should be skipped
	intelDev := filepath.Join(root, "card0", "device")
	if err := os.MkdirAll(intelDev, 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(intelDev, "vendor"), []byte("0x8086\n"), 0o644)

	// AMD card1
	amdDev := filepath.Join(root, "card1", "device")
	hwmon := filepath.Join(amdDev, "hwmon", "hwmon3")
	if err := os.MkdirAll(hwmon, 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(amdDev, "vendor"), []byte("0x1002\n"), 0o644)
	_ = os.WriteFile(filepath.Join(amdDev, "product_name"), []byte("AMD Radeon RX 7800 XT\n"), 0o644)
	_ = os.WriteFile(filepath.Join(amdDev, "gpu_busy_percent"), []byte("47\n"), 0o644)
	_ = os.WriteFile(filepath.Join(amdDev, "mem_info_vram_used"), []byte("4294967296\n"), 0o644)   // 4096 MB
	_ = os.WriteFile(filepath.Join(amdDev, "mem_info_vram_total"), []byte("17179869184\n"), 0o644) // 16384 MB
	_ = os.WriteFile(filepath.Join(hwmon, "temp1_input"), []byte("58500\n"), 0o644)                // 58.5 C

	m := readAMDGPUFromDRMRoot(root)
	if m == nil {
		t.Fatalf("expected non-nil AMD GPUMetrics")
	}
	if m.Name == nil || *m.Name != "AMD Radeon RX 7800 XT" {
		t.Fatalf("name=%v", m.Name)
	}
	if m.Usage == nil || *m.Usage != 47 {
		t.Fatalf("usage=%v", m.Usage)
	}
	if m.VramUsedMB == nil || *m.VramUsedMB != 4096 {
		t.Fatalf("vramUsed=%v", m.VramUsedMB)
	}
	if m.VramTotalMB == nil || *m.VramTotalMB != 16384 {
		t.Fatalf("vramTotal=%v", m.VramTotalMB)
	}
	if m.TempC == nil || *m.TempC != 58.5 {
		t.Fatalf("tempC=%v", m.TempC)
	}
}
