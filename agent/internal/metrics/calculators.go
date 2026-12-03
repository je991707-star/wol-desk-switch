package metrics

import (
	"math"
	"strings"
	"time"
)

type CPUTimesSample struct {
	Idle  float64
	Total float64
}

type NetBytesSample struct {
	BytesRecv uint64
	BytesSent uint64
	At        time.Time
}

type GPUEngineSample struct {
	InstanceName string
	Value        float64
}

// CalculateCPUUsage computes overall CPU usage percentage [0, 100] from two cumulative CPU time snapshots.
func CalculateCPUUsage(prev, curr CPUTimesSample) *float64 {
	totalDelta := curr.Total - prev.Total
	idleDelta := curr.Idle - prev.Idle
	if totalDelta <= 0 || idleDelta < 0 || math.IsNaN(totalDelta) || math.IsNaN(idleDelta) {
		return nil
	}
	busyDelta := totalDelta - idleDelta
	if busyDelta < 0 {
		busyDelta = 0
	}
	pct := clamp(busyDelta/totalDelta*100.0, 0, 100)
	rounded := round1(pct)
	return &rounded
}

// CalculateNetworkRatesKBps computes RX and TX rates in KB/s from two byte counter snapshots.
func CalculateNetworkRatesKBps(prev, curr NetBytesSample) *NetMetrics {
	elapsed := curr.At.Sub(prev.At).Seconds()
	if elapsed <= 0 {
		return nil
	}
	if curr.BytesRecv < prev.BytesRecv || curr.BytesSent < prev.BytesSent {
		return nil
	}
	rx := round1(float64(curr.BytesRecv-prev.BytesRecv) / 1024.0 / elapsed)
	tx := round1(float64(curr.BytesSent-prev.BytesSent) / 1024.0 / elapsed)
	if rx < 0 {
		rx = 0
	}
	if tx < 0 {
		tx = 0
	}
	return &NetMetrics{
		RxKBps: rx,
		TxKBps: tx,
	}
}

// AggregateGPU3DEngineUsage sums Utilization Percentage across GPU Engine instances matching engtype_3D
// (optionally filtered by adapter LUID token), clamping the result to [0, 100].
func AggregateGPU3DEngineUsage(samples []GPUEngineSample, luidFilter string) *float64 {
	luidLower := strings.ToLower(luidFilter)
	matched := false
	sum := 0.0

	for _, s := range samples {
		if s.InstanceName == "" {
			continue
		}
		nameLower := strings.ToLower(s.InstanceName)
		if !strings.Contains(nameLower, "engtype_3d") {
			continue
		}
		if luidLower != "" && !strings.Contains(nameLower, luidLower) {
			continue
		}
		if math.IsNaN(s.Value) || math.IsInf(s.Value, 0) {
			continue
		}
		matched = true
		if s.Value > 0 {
			sum += s.Value
		}
	}

	if !matched {
		return nil
	}
	rounded := round1(clamp(sum, 0, 100))
	return &rounded
}

func clamp(v, minV, maxV float64) float64 {
	if v < minV {
		return minV
	}
	if v > maxV {
		return maxV
	}
	return v
}

func round1(v float64) float64 {
	return math.Round(v*10) / 10
}
