namespace WolAgent.Metrics;

public readonly record struct CpuTimesSample(ulong IdleTicks, ulong KernelTicks, ulong UserTicks);

public readonly record struct NetworkBytesSample(long BytesReceived, long BytesSent, long TimestampTicks);

public readonly record struct GpuEngineSample(string InstanceName, double Value);

/// <summary>
/// Pure C# metric math helpers for unit testing.
/// </summary>
public static class MetricsCalculators
{
    /// <summary>
    /// Computes CPU utilization percentage from two GetSystemTimes snapshots.
    /// Note: Win32 KernelTicks already includes IdleTicks.
    /// </summary>
    public static double? CalculateCpuUsage(CpuTimesSample previous, CpuTimesSample current)
    {
        if (current.IdleTicks < previous.IdleTicks ||
            current.KernelTicks < previous.KernelTicks ||
            current.UserTicks < previous.UserTicks)
        {
            return null;
        }

        var idleDelta = current.IdleTicks - previous.IdleTicks;
        var kernelDelta = current.KernelTicks - previous.KernelTicks;
        var userDelta = current.UserTicks - previous.UserTicks;
        var totalDelta = kernelDelta + userDelta;

        if (totalDelta == 0)
        {
            return null;
        }

        var busyDelta = totalDelta > idleDelta ? totalDelta - idleDelta : 0UL;
        var percent = (double)busyDelta / totalDelta * 100.0;
        return Math.Round(Math.Clamp(percent, 0.0, 100.0), 1);
    }

    /// <summary>
    /// Computes RX/TX rates in KB/s from two byte counter snapshots.
    /// </summary>
    public static NetMetrics? CalculateNetworkRatesKBps(
        NetworkBytesSample previous,
        NetworkBytesSample current,
        long ticksPerSecond = TimeSpan.TicksPerSecond)
    {
        var elapsedTicks = current.TimestampTicks - previous.TimestampTicks;
        if (elapsedTicks <= 0 || ticksPerSecond <= 0)
        {
            return null;
        }

        var rxDelta = current.BytesReceived - previous.BytesReceived;
        var txDelta = current.BytesSent - previous.BytesSent;
        if (rxDelta < 0 || txDelta < 0)
        {
            return null;
        }

        var elapsedSeconds = (double)elapsedTicks / ticksPerSecond;
        var rxKBps = Math.Round(rxDelta / 1024.0 / elapsedSeconds, 1);
        var txKBps = Math.Round(txDelta / 1024.0 / elapsedSeconds, 1);
        return new NetMetrics(Math.Max(0.0, rxKBps), Math.Max(0.0, txKBps));
    }

    /// <summary>
    /// Sums Utilization Percentage across all GPU Engine instances matching engtype_3D
    /// (optionally filtered by adapter LUID token such as "luid_0x00000000_0x000093E6"),
    /// clamped to [0, 100].
    /// </summary>
    public static double? AggregateGpu3DEngineUsage(
        IEnumerable<GpuEngineSample> samples,
        string? luidFilter = null)
    {
        var matchedAny = false;
        var sum = 0.0;

        foreach (var sample in samples)
        {
            if (string.IsNullOrEmpty(sample.InstanceName))
            {
                continue;
            }

            if (!sample.InstanceName.Contains("engtype_3D", StringComparison.OrdinalIgnoreCase))
            {
                continue;
            }

            if (!string.IsNullOrEmpty(luidFilter) &&
                !sample.InstanceName.Contains(luidFilter, StringComparison.OrdinalIgnoreCase))
            {
                continue;
            }

            if (double.IsNaN(sample.Value) || double.IsInfinity(sample.Value))
            {
                continue;
            }

            matchedAny = true;
            if (sample.Value > 0.0)
            {
                sum += sample.Value;
            }
        }

        if (!matchedAny)
        {
            return null;
        }

        return Math.Round(Math.Clamp(sum, 0.0, 100.0), 1);
    }
}
