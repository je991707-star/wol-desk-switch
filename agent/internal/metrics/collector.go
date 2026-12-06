package metrics

import (
	"context"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/shirou/gopsutil/v4/cpu"
	"github.com/shirou/gopsutil/v4/host"
	"github.com/shirou/gopsutil/v4/mem"
	gnet "github.com/shirou/gopsutil/v4/net"

	"rouse-host/internal/netinfo"
)

type Collector interface {
	Collect(ctx context.Context) Snapshot
	Reset()
	Close()
}

type SystemCollector struct {
	configuredMAC string
	logger        *slog.Logger
	gpu           *gpuProbe

	cpuNameLoaded bool
	cpuName       *string
	prevCPU       *CPUTimesSample

	prevNet       *NetBytesSample
	prevNetName   string

	errMu         sync.Mutex
	lastErrLogged map[string]time.Time
}

const errorLogThrottle = 5 * time.Minute

func NewSystemCollector(configuredMAC string, logger *slog.Logger) *SystemCollector {
	if logger == nil {
		logger = slog.Default()
	}
	return &SystemCollector{
		configuredMAC: configuredMAC,
		logger:        logger,
		gpu:           newGPUProbe(),
		lastErrLogged: make(map[string]time.Time),
	}
}

func (c *SystemCollector) Reset() {
	c.prevCPU = nil
	c.prevNet = nil
	c.prevNetName = ""
	c.gpu.Reset()
}

func (c *SystemCollector) Close() {
	c.gpu.Close()
}

func (c *SystemCollector) Collect(ctx context.Context) Snapshot {
	snap := Snapshot{
		Ts: time.Now().UTC().Format(time.RFC3339),
	}

	snap.CPU = c.collectCPU(ctx)
	snap.Mem = c.collectMem(ctx)
	snap.GPU = c.gpu.Read(c.logThrottled)

	disks, err := collectFixedDisks(ctx)
	if err != nil {
		c.logThrottled("disks", err)
	} else {
		snap.Disks = disks
	}

	snap.Net = c.collectNet(ctx)

	if up, err := host.UptimeWithContext(ctx); err != nil {
		c.logThrottled("uptime", err)
	} else {
		snap.UptimeSec = int64(up)
	}

	return snap
}

func (c *SystemCollector) collectCPU(ctx context.Context) *CPUMetrics {
	if !c.cpuNameLoaded {
		c.cpuNameLoaded = true
		if infos, err := cpu.InfoWithContext(ctx); err != nil {
			c.logThrottled("cpu_name", err)
		} else if len(infos) > 0 {
			name := strings.TrimSpace(infos[0].ModelName)
			if name != "" {
				c.cpuName = &name
			}
		}
	}

	times, err := cpu.TimesWithContext(ctx, false)
	if err != nil || len(times) == 0 {
		if err != nil {
			c.logThrottled("cpu_times", err)
		}
		if c.cpuName == nil {
			return nil
		}
		return &CPUMetrics{Usage: nil, Name: c.cpuName}
	}

	t := times[0]
	total := t.User + t.System + t.Idle + t.Nice + t.Iowait + t.Irq + t.Softirq + t.Steal
	curr := CPUTimesSample{
		Idle:  t.Idle + t.Iowait,
		Total: total,
	}

	var usage *float64
	if c.prevCPU != nil {
		usage = CalculateCPUUsage(*c.prevCPU, curr)
	}
	c.prevCPU = &curr

	return &CPUMetrics{
		Usage: usage,
		Name:  c.cpuName,
	}
}

func (c *SystemCollector) collectMem(ctx context.Context) *MemMetrics {
	vm, err := mem.VirtualMemoryWithContext(ctx)
	if err != nil || vm == nil {
		if err != nil {
			c.logThrottled("mem", err)
		}
		return nil
	}
	const mb = 1024 * 1024
	return &MemMetrics{
		UsedMB:  int64(vm.Used / mb),
		TotalMB: int64(vm.Total / mb),
	}
}

func (c *SystemCollector) collectNet(ctx context.Context) *NetMetrics {
	primary, err := netinfo.ResolvePrimary(c.configuredMAC)
	if err != nil || primary.Name == "" {
		if err != nil {
			c.logThrottled("net_iface", err)
		}
		c.prevNet = nil
		c.prevNetName = ""
		return nil
	}

	counters, err := gnet.IOCountersWithContext(ctx, true)
	if err != nil {
		c.logThrottled("net_io", err)
		return nil
	}

	var matched *gnet.IOCountersStat
	for i := range counters {
		if strings.EqualFold(counters[i].Name, primary.Name) {
			matched = &counters[i]
			break
		}
	}
	if matched == nil {
		c.prevNet = nil
		c.prevNetName = ""
		return nil
	}

	curr := NetBytesSample{
		BytesRecv: matched.BytesRecv,
		BytesSent: matched.BytesSent,
		At:        time.Now(),
	}

	var rates *NetMetrics
	if c.prevNet != nil && strings.EqualFold(c.prevNetName, matched.Name) {
		rates = CalculateNetworkRatesKBps(*c.prevNet, curr)
	}
	c.prevNet = &curr
	c.prevNetName = matched.Name
	return rates
}

func (c *SystemCollector) logThrottled(source string, err error) {
	if err == nil {
		return
	}
	now := time.Now()
	c.errMu.Lock()
	last, ok := c.lastErrLogged[source]
	if ok && now.Sub(last) < errorLogThrottle {
		c.errMu.Unlock()
		return
	}
	c.lastErrLogged[source] = now
	c.errMu.Unlock()

	c.logger.Warn("metrics probe failed", "source", source, "err", err)
}
