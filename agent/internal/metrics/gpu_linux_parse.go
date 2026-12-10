package metrics

import (
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// parseNvidiaSmiCSV parses `nvidia-smi --query-gpu=name,utilization.gpu,memory.used,memory.total,temperature.gpu --format=csv,noheader,nounits`.
func parseNvidiaSmiCSV(raw string) *GPUMetrics {
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		cols := strings.Split(line, ",")
		if len(cols) < 5 {
			continue
		}
		name := strings.TrimSpace(cols[0])
		usage := parseOptFloat(cols[1])
		vramUsed := parseOptInt64(cols[2])
		vramTotal := parseOptInt64(cols[3])
		tempC := parseOptFloat(cols[4])

		if name == "" && usage == nil && vramUsed == nil && vramTotal == nil && tempC == nil {
			continue
		}
		if usage != nil {
			clamped := math.Max(0, math.Min(100, *usage))
			rounded := round1(clamped)
			usage = &rounded
		}
		if tempC != nil {
			rounded := round1(*tempC)
			tempC = &rounded
		}
		var namePtr *string
		if name != "" {
			n := name
			namePtr = &n
		}
		return &GPUMetrics{
			Name:        namePtr,
			Usage:       usage,
			VramUsedMB:  vramUsed,
			VramTotalMB: vramTotal,
			TempC:       tempC,
		}
	}
	return nil
}

// readAMDGPUFromDRMRoot scans a Linux `/sys/class/drm` directory for an AMD (vendor 0x1002) GPU.
func readAMDGPUFromDRMRoot(drmRoot string) *GPUMetrics {
	entries, err := os.ReadDir(drmRoot)
	if err != nil {
		return nil
	}
	var cards []string
	for _, e := range entries {
		name := e.Name()
		if !strings.HasPrefix(name, "card") || strings.Contains(name, "-") {
			continue
		}
		if _, numErr := strconv.Atoi(strings.TrimPrefix(name, "card")); numErr != nil {
			continue
		}
		cards = append(cards, name)
	}
	sort.Strings(cards)

	for _, card := range cards {
		devDir := filepath.Join(drmRoot, card, "device")
		vendor := strings.ToLower(readTrimmedFile(filepath.Join(devDir, "vendor")))
		if vendor != "0x1002" {
			continue
		}

		usage := parseOptFloat(readTrimmedFile(filepath.Join(devDir, "gpu_busy_percent")))
		if usage != nil {
			clamped := math.Max(0, math.Min(100, *usage))
			rounded := round1(clamped)
			usage = &rounded
		}

		vramUsed := bytesToMBPtr(readTrimmedFile(filepath.Join(devDir, "mem_info_vram_used")))
		vramTotal := bytesToMBPtr(readTrimmedFile(filepath.Join(devDir, "mem_info_vram_total")))
		tempC := readLinuxHwmonTempC(filepath.Join(devDir, "hwmon"))

		if usage == nil && vramUsed == nil && vramTotal == nil && tempC == nil {
			continue
		}

		name := readTrimmedFile(filepath.Join(devDir, "product_name"))
		if name == "" {
			if devID := strings.TrimPrefix(strings.ToLower(readTrimmedFile(filepath.Join(devDir, "device"))), "0x"); devID != "" {
				name = "AMD Radeon GPU (" + strings.ToUpper(devID) + ")"
			} else {
				name = "AMD Radeon GPU"
			}
		}

		var namePtr *string
		if name != "" {
			n := name
			namePtr = &n
		}
		return &GPUMetrics{
			Name:        namePtr,
			Usage:       usage,
			VramUsedMB:  vramUsed,
			VramTotalMB: vramTotal,
			TempC:       tempC,
		}
	}
	return nil
}

func readLinuxHwmonTempC(hwmonDir string) *float64 {
	entries, err := os.ReadDir(hwmonDir)
	if err != nil {
		return nil
	}
	for _, e := range entries {
		if !strings.HasPrefix(e.Name(), "hwmon") {
			continue
		}
		raw := readTrimmedFile(filepath.Join(hwmonDir, e.Name(), "temp1_input"))
		milli, err := strconv.ParseFloat(raw, 64)
		if err != nil || milli <= 0 {
			continue
		}
		v := round1(milli / 1000.0)
		return &v
	}
	return nil
}

func readTrimmedFile(path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

func parseOptFloat(raw string) *float64 {
	s := strings.TrimSpace(raw)
	if s == "" || strings.EqualFold(s, "[n/a]") || strings.EqualFold(s, "n/a") {
		return nil
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return nil
	}
	return &v
}

func parseOptInt64(raw string) *int64 {
	s := strings.TrimSpace(raw)
	if s == "" || strings.EqualFold(s, "[n/a]") || strings.EqualFold(s, "n/a") {
		return nil
	}
	if v, err := strconv.ParseInt(s, 10, 64); err == nil {
		return &v
	}
	if f, err := strconv.ParseFloat(s, 64); err == nil && !math.IsNaN(f) && !math.IsInf(f, 0) {
		v := int64(math.Round(f))
		return &v
	}
	return nil
}

func bytesToMBPtr(raw string) *int64 {
	b := parseOptInt64(raw)
	if b == nil || *b < 0 {
		return nil
	}
	mb := *b / (1024 * 1024)
	return &mb
}
