using System.Text.Json;
using System.Text.Json.Serialization;
using WolAgent.Metrics;
using Xunit;

namespace WolAgent.Tests;

public sealed class MetricsTests
{
    private static readonly JsonSerializerOptions JsonOptions = new()
    {
        DefaultIgnoreCondition = JsonIgnoreCondition.Never,
    };

    [Fact]
    public void CalculateCpuUsage_ComputesExpectedPercentageFromDeltas()
    {
        // Kernel delta = 800 (includes 700 idle => 100 busy kernel), User delta = 200 => Total = 1000, Busy = 300 => 30.0%
        var prev = new CpuTimesSample(IdleTicks: 1000, KernelTicks: 2000, UserTicks: 500);
        var curr = new CpuTimesSample(IdleTicks: 1700, KernelTicks: 2800, UserTicks: 700);

        var usage = MetricsCalculators.CalculateCpuUsage(prev, curr);

        Assert.Equal(30.0, usage);
    }

    [Fact]
    public void CalculateCpuUsage_HandlesFullLoadZeroLoadAndInvalidDeltas()
    {
        var fullPrev = new CpuTimesSample(100, 200, 300);
        var fullCurr = new CpuTimesSample(100, 500, 500); // idleDelta=0, totalDelta=500 -> 100%
        Assert.Equal(100.0, MetricsCalculators.CalculateCpuUsage(fullPrev, fullCurr));

        var idlePrev = new CpuTimesSample(100, 200, 300);
        var idleCurr = new CpuTimesSample(600, 700, 300); // idleDelta=500, totalDelta=500 -> 0%
        Assert.Equal(0.0, MetricsCalculators.CalculateCpuUsage(idlePrev, idleCurr));

        // Zero total delta -> null
        Assert.Null(MetricsCalculators.CalculateCpuUsage(idlePrev, idlePrev));

        // Regressing counter -> null
        Assert.Null(MetricsCalculators.CalculateCpuUsage(idleCurr, idlePrev));
    }

    [Fact]
    public void CalculateNetworkRatesKBps_ComputesExpectedRxAndTxRates()
    {
        const long tps = 10_000_000L; // 1 second
        var prev = new NetworkBytesSample(BytesReceived: 100_000, BytesSent: 50_000, TimestampTicks: 10 * tps);
        // +204,800 bytes RX in 2.0s => 100.0 KB/s; +10,240 bytes TX in 2.0s => 5.0 KB/s
        var curr = new NetworkBytesSample(BytesReceived: 304_800, BytesSent: 60_240, TimestampTicks: 12 * tps);

        var rates = MetricsCalculators.CalculateNetworkRatesKBps(prev, curr, tps);

        Assert.NotNull(rates);
        Assert.Equal(100.0, rates.RxKBps);
        Assert.Equal(5.0, rates.TxKBps);
    }

    [Fact]
    public void CalculateNetworkRatesKBps_ReturnsNullOnNonPositiveElapsedOrCounterReset()
    {
        const long tps = 10_000_000L;
        var prev = new NetworkBytesSample(5000, 5000, 100);
        Assert.Null(MetricsCalculators.CalculateNetworkRatesKBps(prev, prev, tps));

        var reset = new NetworkBytesSample(1000, 6000, 100 + tps);
        Assert.Null(MetricsCalculators.CalculateNetworkRatesKBps(prev, reset, tps));
    }

    [Fact]
    public void AggregateGpu3DEngineUsage_SumsOnly3DInstancesAndClampsTo100()
    {
        var samples = new[]
        {
            new GpuEngineSample("pid_100_luid_0x00000000_0x000093E6_phys_0_eng_0_engtype_3D", 45.4),
            new GpuEngineSample("pid_200_luid_0x00000000_0x000093E6_phys_0_eng_0_engtype_3D", 31.2),
            new GpuEngineSample("pid_300_luid_0x00000000_0x000093E6_phys_0_eng_1_engtype_Copy", 90.0),
            new GpuEngineSample("pid_400_luid_0x00000000_0x000093E6_phys_0_eng_2_engtype_VideoDecode", 80.0),
            new GpuEngineSample("pid_500_luid_0x00000000_0x0000AAAA_phys_0_eng_0_engtype_3D", 15.0),
        };

        // Filtered by LUID -> 45.4 + 31.2 = 76.6
        Assert.Equal(76.6, MetricsCalculators.AggregateGpu3DEngineUsage(samples, "luid_0x00000000_0x000093E6"));

        // Over 100 clamps to 100.0
        var overloaded = new[]
        {
            new GpuEngineSample("pid_1_luid_0x0_0x1_phys_0_eng_0_engtype_3D", 72.5),
            new GpuEngineSample("pid_2_luid_0x0_0x1_phys_0_eng_0_engtype_3D", 55.3),
        };
        Assert.Equal(100.0, MetricsCalculators.AggregateGpu3DEngineUsage(overloaded));

        // No 3D instances -> null
        var non3D = new[]
        {
            new GpuEngineSample("pid_1_luid_0x0_0x1_phys_0_eng_1_engtype_Copy", 12.0),
        };
        Assert.Null(MetricsCalculators.AggregateGpu3DEngineUsage(non3D));
    }

    [Fact]
    public void MetricsSnapshot_SerializesNullFieldsExplicitlyInExpectedSchema()
    {
        var snapshot = new MetricsSnapshot(
            Ts: "2026-12-03T08:00:00Z",
            Cpu: new CpuMetrics(Usage: 23.5, Name: "AMD Ryzen 5 3600"),
            Mem: new MemMetrics(UsedMB: 14200, TotalMB: 32768),
            Gpu: new GpuMetrics(
                Name: "Intel UHD Graphics",
                Usage: 8.0,
                VramUsedMB: null,
                VramTotalMB: null,
                TempC: null),
            Disks: [new DiskMetrics("C:", 410.2, 931.5)],
            Net: null,
            UptimeSec: 3600);

        var json = JsonSerializer.Serialize(snapshot, JsonOptions);
        using var doc = JsonDocument.Parse(json);
        var root = doc.RootElement;

        Assert.Equal("2026-12-03T08:00:00Z", root.GetProperty("ts").GetString());
        Assert.Equal(23.5, root.GetProperty("cpu").GetProperty("usage").GetDouble());
        Assert.Equal("AMD Ryzen 5 3600", root.GetProperty("cpu").GetProperty("name").GetString());
        Assert.Equal(14200, root.GetProperty("mem").GetProperty("usedMB").GetInt64());
        Assert.Equal(32768, root.GetProperty("mem").GetProperty("totalMB").GetInt64());

        var gpu = root.GetProperty("gpu");
        Assert.Equal("Intel UHD Graphics", gpu.GetProperty("name").GetString());
        Assert.Equal(8.0, gpu.GetProperty("usage").GetDouble());
        Assert.Equal(JsonValueKind.Null, gpu.GetProperty("vramUsedMB").ValueKind);
        Assert.Equal(JsonValueKind.Null, gpu.GetProperty("vramTotalMB").ValueKind);
        Assert.Equal(JsonValueKind.Null, gpu.GetProperty("tempC").ValueKind);

        Assert.Equal(JsonValueKind.Null, root.GetProperty("net").ValueKind);
        Assert.Equal(3600, root.GetProperty("uptimeSec").GetInt64());
    }
}
