using System.Text.Json.Serialization;

namespace WolAgent.Metrics;

public sealed record MetricsSnapshot(
    [property: JsonPropertyName("ts")] string Ts,
    [property: JsonPropertyName("cpu")] CpuMetrics? Cpu,
    [property: JsonPropertyName("mem")] MemMetrics? Mem,
    [property: JsonPropertyName("gpu")] GpuMetrics? Gpu,
    [property: JsonPropertyName("disks")] IReadOnlyList<DiskMetrics>? Disks,
    [property: JsonPropertyName("net")] NetMetrics? Net,
    [property: JsonPropertyName("uptimeSec")] long UptimeSec);

public sealed record CpuMetrics(
    [property: JsonPropertyName("usage")] double? Usage,
    [property: JsonPropertyName("name")] string? Name);

public sealed record MemMetrics(
    [property: JsonPropertyName("usedMB")] long UsedMB,
    [property: JsonPropertyName("totalMB")] long TotalMB);

public sealed record GpuMetrics(
    [property: JsonPropertyName("name")] string? Name,
    [property: JsonPropertyName("usage")] double? Usage,
    [property: JsonPropertyName("vramUsedMB")] long? VramUsedMB,
    [property: JsonPropertyName("vramTotalMB")] long? VramTotalMB,
    [property: JsonPropertyName("tempC")] double? TempC);

public sealed record DiskMetrics(
    [property: JsonPropertyName("name")] string Name,
    [property: JsonPropertyName("usedGB")] double UsedGB,
    [property: JsonPropertyName("totalGB")] double TotalGB);

public sealed record NetMetrics(
    [property: JsonPropertyName("rxKBps")] double RxKBps,
    [property: JsonPropertyName("txKBps")] double TxKBps);
