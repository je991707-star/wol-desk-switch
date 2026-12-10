//go:build linux

package metrics

import (
	"context"
	"os/exec"
	"time"
)

type gpuProbe struct {
	nvidiaSmiPath string
}

func newGPUProbe() *gpuProbe {
	smi, _ := exec.LookPath("nvidia-smi")
	return &gpuProbe{
		nvidiaSmiPath: smi,
	}
}

func (g *gpuProbe) Reset() {}

func (g *gpuProbe) Read(onError func(source string, err error)) *GPUMetrics {
	// 1. NVIDIA via nvidia-smi (zero CGO, works across all x64 Linux distros with NVIDIA drivers)
	if g.nvidiaSmiPath != "" {
		ctx, cancel := context.WithTimeout(context.Background(), 1200*time.Millisecond)
		out, err := exec.CommandContext(
			ctx,
			g.nvidiaSmiPath,
			"--query-gpu=name,utilization.gpu,memory.used,memory.total,temperature.gpu",
			"--format=csv,noheader,nounits",
		).Output()
		cancel()
		if err != nil {
			if onError != nil {
				onError("gpu.nvidia-smi", err)
			}
		} else if m := parseNvidiaSmiCSV(string(out)); m != nil {
			return m
		}
	}

	// 2. AMD via /sys/class/drm sysfs (pure Go, zero subprocesses, rootless)
	if m := readAMDGPUFromDRMRoot("/sys/class/drm"); m != nil {
		return m
	}

	return nil
}

func (g *gpuProbe) Close() {}
