package metrics

import (
	"encoding/json"
	"testing"
	"time"
)

func TestCalculateCPUUsage(t *testing.T) {
	// total delta = 1000, idle delta = 700 -> busy = 300 -> 30.0%
	got := CalculateCPUUsage(
		CPUTimesSample{Idle: 1000, Total: 2500},
		CPUTimesSample{Idle: 1700, Total: 3500},
	)
	if got == nil || *got != 30.0 {
		t.Fatalf("got %v, want 30.0", got)
	}

	// Full load -> 100.0%
	full := CalculateCPUUsage(
		CPUTimesSample{Idle: 100, Total: 500},
		CPUTimesSample{Idle: 100, Total: 1000},
	)
	if full == nil || *full != 100.0 {
		t.Fatalf("got %v, want 100.0", full)
	}

	// Zero delta -> nil
	if z := CalculateCPUUsage(CPUTimesSample{Idle: 10, Total: 20}, CPUTimesSample{Idle: 10, Total: 20}); z != nil {
		t.Fatalf("expected nil on zero delta, got %v", *z)
	}
}

func TestCalculateNetworkRatesKBps(t *testing.T) {
	t0 := time.Date(2026, 12, 3, 8, 0, 0, 0, time.UTC)
	rates := CalculateNetworkRatesKBps(
		NetBytesSample{BytesRecv: 100_000, BytesSent: 50_000, At: t0},
		NetBytesSample{BytesRecv: 304_800, BytesSent: 60_240, At: t0.Add(2 * time.Second)},
	)
	if rates == nil {
		t.Fatalf("expected non-nil rates")
	}
	if rates.RxKBps != 100.0 || rates.TxKBps != 5.0 {
		t.Fatalf("got %+v, want Rx=100.0 Tx=5.0", rates)
	}

	// Counter reset -> nil
	if reset := CalculateNetworkRatesKBps(
		NetBytesSample{BytesRecv: 5000, BytesSent: 5000, At: t0},
		NetBytesSample{BytesRecv: 1000, BytesSent: 6000, At: t0.Add(time.Second)},
	); reset != nil {
		t.Fatalf("expected nil on counter reset, got %+v", reset)
	}
}

func TestAggregateGPU3DEngineUsage(t *testing.T) {
	samples := []GPUEngineSample{
		{InstanceName: "pid_100_luid_0x00000000_0x000093E6_phys_0_eng_0_engtype_3D", Value: 45.4},
		{InstanceName: "pid_200_luid_0x00000000_0x000093E6_phys_0_eng_0_engtype_3D", Value: 31.2},
		{InstanceName: "pid_300_luid_0x00000000_0x000093E6_phys_0_eng_1_engtype_Copy", Value: 90.0},
		{InstanceName: "pid_400_luid_0x00000000_0x0000AAAA_phys_0_eng_0_engtype_3D", Value: 15.0},
	}

	got := AggregateGPU3DEngineUsage(samples, "luid_0x00000000_0x000093E6")
	if got == nil || *got != 76.6 {
		t.Fatalf("got %v, want 76.6", got)
	}

	clamped := AggregateGPU3DEngineUsage([]GPUEngineSample{
		{InstanceName: "pid_1_engtype_3D", Value: 72.5},
		{InstanceName: "pid_2_engtype_3D", Value: 55.3},
	}, "")
	if clamped == nil || *clamped != 100.0 {
		t.Fatalf("got %v, want 100.0", clamped)
	}

	none := AggregateGPU3DEngineUsage([]GPUEngineSample{
		{InstanceName: "pid_1_engtype_Copy", Value: 12.0},
	}, "")
	if none != nil {
		t.Fatalf("expected nil when no engtype_3D, got %v", *none)
	}
}

func TestSnapshotNullFieldsSerializeExplicitly(t *testing.T) {
	usage := 8.0
	gpuName := "Intel UHD Graphics"
	snap := Snapshot{
		Ts:  "2026-12-03T08:00:00Z",
		CPU: nil,
		Mem: nil,
		GPU: &GPUMetrics{
			Name:        &gpuName,
			Usage:       &usage,
			VramUsedMB:  nil,
			VramTotalMB: nil,
			TempC:       nil,
		},
		Disks:     nil,
		Net:       nil,
		UptimeSec: 3600,
	}

	raw, err := json.Marshal(snap)
	if err != nil {
		t.Fatal(err)
	}

	var decoded map[string]any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatal(err)
	}

	for _, key := range []string{"cpu", "mem", "disks", "net"} {
		v, exists := decoded[key]
		if !exists || v != nil {
			t.Errorf("expected key %q to exist as explicit null, exists=%v val=%v", key, exists, v)
		}
	}
	gpuMap := decoded["gpu"].(map[string]any)
	for _, key := range []string{"vramUsedMB", "vramTotalMB", "tempC"} {
		v, exists := gpuMap[key]
		if !exists || v != nil {
			t.Errorf("expected gpu.%s to exist as explicit null, exists=%v val=%v", key, exists, v)
		}
	}
}
