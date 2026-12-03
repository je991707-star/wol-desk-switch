using System.Diagnostics;
using System.Runtime.InteropServices;
using System.Runtime.Versioning;
using Microsoft.Win32;

namespace WolAgent.Metrics;

[SupportedOSPlatform("windows")]
public sealed class Win32SystemProbes
{
    private const string CpuNameRegistryPath = @"HKEY_LOCAL_MACHINE\HARDWARE\DESCRIPTION\System\CentralProcessor\0";
    private const string CpuNameRegistryValue = "ProcessorNameString";

    private string? _cachedCpuName;
    private bool _cpuNameLoaded;

    private CpuTimesSample? _prevCpuSample;
    private NetworkBytesSample? _prevNetSample;
    private string? _prevNetAdapterId;

    public void ResetDeltas()
    {
        _prevCpuSample = null;
        _prevNetSample = null;
        _prevNetAdapterId = null;
    }

    public string? ReadCpuName()
    {
        if (_cpuNameLoaded)
        {
            return _cachedCpuName;
        }

        _cpuNameLoaded = true;
        var raw = Registry.GetValue(CpuNameRegistryPath, CpuNameRegistryValue, null) as string;
        _cachedCpuName = string.IsNullOrWhiteSpace(raw) ? null : raw.Trim();
        return _cachedCpuName;
    }

    public CpuMetrics ReadCpu()
    {
        var name = ReadCpuName();
        if (!GetSystemTimes(out var idle, out var kernel, out var user))
        {
            throw new InvalidOperationException($"GetSystemTimes failed (Win32={Marshal.GetLastWin32Error()})");
        }

        var current = new CpuTimesSample(idle.ToUInt64(), kernel.ToUInt64(), user.ToUInt64());
        double? usage = null;
        if (_prevCpuSample is CpuTimesSample prev)
        {
            usage = MetricsCalculators.CalculateCpuUsage(prev, current);
        }

        _prevCpuSample = current;
        return new CpuMetrics(usage, name);
    }

    public MemMetrics ReadMemory()
    {
        var status = new MEMORYSTATUSEX
        {
            dwLength = (uint)Marshal.SizeOf<MEMORYSTATUSEX>(),
        };

        if (!GlobalMemoryStatusEx(ref status))
        {
            throw new InvalidOperationException($"GlobalMemoryStatusEx failed (Win32={Marshal.GetLastWin32Error()})");
        }

        const ulong bytesPerMB = 1024UL * 1024UL;
        var totalMB = (long)(status.ullTotalPhys / bytesPerMB);
        var usedBytes = status.ullTotalPhys >= status.ullAvailPhys
            ? status.ullTotalPhys - status.ullAvailPhys
            : 0UL;
        var usedMB = (long)(usedBytes / bytesPerMB);
        return new MemMetrics(usedMB, totalMB);
    }

    public IReadOnlyList<DiskMetrics> ReadDisks()
    {
        const double bytesPerGB = 1024.0 * 1024.0 * 1024.0;
        var result = new List<DiskMetrics>();

        foreach (var drive in DriveInfo.GetDrives())
        {
            if (drive.DriveType != DriveType.Fixed || !drive.IsReady)
            {
                continue;
            }

            var totalBytes = drive.TotalSize;
            if (totalBytes <= 0)
            {
                continue;
            }

            var usedBytes = Math.Max(0L, totalBytes - drive.TotalFreeSpace);
            var label = drive.Name.TrimEnd('\\');
            result.Add(new DiskMetrics(
                Name: label,
                UsedGB: Math.Round(usedBytes / bytesPerGB, 1),
                TotalGB: Math.Round(totalBytes / bytesPerGB, 1)));
        }

        return result;
    }

    public NetMetrics? ReadNetwork(string? configuredMac)
    {
        var adapter = NetworkMacResolver.ResolveAdapter(configuredMac);
        if (adapter is null)
        {
            _prevNetSample = null;
            _prevNetAdapterId = null;
            return null;
        }

        var stats = adapter.GetIPStatistics();
        var nowTicks = Stopwatch.GetTimestamp();
        var current = new NetworkBytesSample(stats.BytesReceived, stats.BytesSent, nowTicks);

        NetMetrics? rates = null;
        if (_prevNetAdapterId == adapter.Id && _prevNetSample is NetworkBytesSample prev)
        {
            rates = MetricsCalculators.CalculateNetworkRatesKBps(prev, current, Stopwatch.Frequency);
        }

        _prevNetAdapterId = adapter.Id;
        _prevNetSample = current;
        return rates;
    }

    [StructLayout(LayoutKind.Sequential)]
    private struct FILETIME
    {
        public uint LowDateTime;
        public uint HighDateTime;

        public readonly ulong ToUInt64() => ((ulong)HighDateTime << 32) | LowDateTime;
    }

    [StructLayout(LayoutKind.Sequential)]
    private struct MEMORYSTATUSEX
    {
        public uint dwLength;
        public uint dwMemoryLoad;
        public ulong ullTotalPhys;
        public ulong ullAvailPhys;
        public ulong ullTotalPageFile;
        public ulong ullAvailPageFile;
        public ulong ullTotalVirtual;
        public ulong ullAvailVirtual;
        public ulong ullAvailExtendedVirtual;
    }

    [DllImport("kernel32.dll", SetLastError = true)]
    private static extern bool GetSystemTimes(
        out FILETIME lpIdleTime,
        out FILETIME lpKernelTime,
        out FILETIME lpUserTime);

    [DllImport("kernel32.dll", SetLastError = true)]
    private static extern bool GlobalMemoryStatusEx(ref MEMORYSTATUSEX lpBuffer);
}
