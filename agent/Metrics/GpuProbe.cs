using System.Runtime.InteropServices;
using System.Runtime.Versioning;
using Microsoft.Win32;

namespace WolAgent.Metrics;

/// <summary>
/// Reads GPU metadata (DXGI 64-bit), GPU 3D engine utilization and dedicated VRAM usage (PDH),
/// and NVIDIA GPU temperature via optional dynamic nvml.dll loading.
/// Safe to execute in Windows Service Session 0 (LocalSystem) and on non-NVIDIA hardware.
/// </summary>
[SupportedOSPlatform("windows")]
public sealed class GpuProbe : IDisposable
{
    private const uint NvidiaVendorId = 0x10DE;
    private const uint MicrosoftVendorId = 0x1414;
    private const uint DxgiAdapterFlagSoftware = 2;

    private bool _adapterInfoLoaded;
    private GpuAdapterInfo? _adapterInfo;

    private IntPtr _pdhQuery = IntPtr.Zero;
    private IntPtr _pdhEngineCounter = IntPtr.Zero;
    private IntPtr _pdhVramCounter = IntPtr.Zero;
    private bool _pdhHasBaseline;

    private bool _nvmlInitialized;
    private bool _nvmlAttempted;
    private IntPtr _nvmlLib = IntPtr.Zero;
    private IntPtr _nvmlDeviceHandle = IntPtr.Zero;
    private NvmlGetTempDelegate? _nvmlGetTemp;
    private NvmlShutdownDelegate? _nvmlShutdown;

    public void ResetSamplingState()
    {
        _pdhHasBaseline = false;
    }

    public GpuMetrics? ReadGpu(Action<string, Exception> onSourceError)
    {
        EnsureAdapterInfo(onSourceError);

        double? usage = null;
        long? vramUsedMB = null;
        try
        {
            ReadPdhGpuCounters(out usage, out vramUsedMB);
        }
        catch (Exception ex)
        {
            onSourceError("gpu_pdh", ex);
            ClosePdh();
        }

        double? tempC = null;
        if (_adapterInfo?.IsNvidia == true)
        {
            try
            {
                tempC = ReadNvidiaTemperature();
            }
            catch (Exception ex)
            {
                onSourceError("gpu_nvml", ex);
            }
        }

        if (_adapterInfo is null && usage is null && vramUsedMB is null && tempC is null)
        {
            return null;
        }

        return new GpuMetrics(
            Name: _adapterInfo?.Name,
            Usage: usage,
            VramUsedMB: vramUsedMB,
            VramTotalMB: _adapterInfo?.VramTotalMB,
            TempC: tempC);
    }

    private void EnsureAdapterInfo(Action<string, Exception> onSourceError)
    {
        if (_adapterInfoLoaded)
        {
            return;
        }

        _adapterInfoLoaded = true;
        try
        {
            _adapterInfo = QueryPrimaryAdapterViaDxgi() ?? QueryPrimaryAdapterViaRegistry();
        }
        catch (Exception ex)
        {
            onSourceError("gpu_dxgi", ex);
            _adapterInfo = QueryPrimaryAdapterViaRegistry();
        }
    }

    #region DXGI (64-bit VRAM & LUID)

    private static readonly Guid IidIdxgifactory1 = new("770aae78-f26f-4dba-a829-253c83d1b387");

    private static unsafe GpuAdapterInfo? QueryPrimaryAdapterViaDxgi()
    {
        var iid = IidIdxgifactory1;
        var hr = CreateDXGIFactory1(ref iid, out var factoryPtr);
        if (hr != 0 || factoryPtr == IntPtr.Zero)
        {
            return null;
        }

        try
        {
            // IDXGIFactory1 vtable: IUnknown(0..2), IDXGIObject(3..6), IDXGIFactory(7..11), EnumAdapters1 = slot 12
            var factoryVtable = *(IntPtr**)factoryPtr;
            var enumAdapters1 = (delegate* unmanaged[Stdcall]<IntPtr, uint, out IntPtr, int>)factoryVtable[12];

            GpuAdapterInfo? best = null;
            for (uint index = 0; index < 16; index++)
            {
                var enumHr = enumAdapters1(factoryPtr, index, out var adapterPtr);
                if (enumHr != 0 || adapterPtr == IntPtr.Zero)
                {
                    break;
                }

                try
                {
                    // IDXGIAdapter1 vtable: IUnknown(0..2), IDXGIObject(3..6), IDXGIAdapter(7..9), GetDesc1 = slot 10
                    var adapterVtable = *(IntPtr**)adapterPtr;
                    var getDesc1 = (delegate* unmanaged[Stdcall]<IntPtr, out DXGI_ADAPTER_DESC1, int>)adapterVtable[10];
                    if (getDesc1(adapterPtr, out var desc) != 0)
                    {
                        continue;
                    }

                    var isSoftware = (desc.Flags & DxgiAdapterFlagSoftware) != 0 || desc.VendorId == MicrosoftVendorId;
                    if (isSoftware)
                    {
                        continue;
                    }

                    var name = new string(desc.Description).TrimEnd('\0').Trim();
                    long? totalMB = desc.DedicatedVideoMemory > 0
                        ? (long)((ulong)desc.DedicatedVideoMemory / (1024UL * 1024UL))
                        : null;
                    var luidToken = $"luid_0x{desc.AdapterLuidHighPart:X8}_0x{desc.AdapterLuidLowPart:X8}";
                    var candidate = new GpuAdapterInfo(
                        Name: string.IsNullOrEmpty(name) ? null : name,
                        VramTotalMB: totalMB,
                        LuidToken: luidToken,
                        IsNvidia: desc.VendorId == NvidiaVendorId || name.Contains("NVIDIA", StringComparison.OrdinalIgnoreCase));

                    // Prefer discrete GPU with largest dedicated VRAM
                    if (best is null || (candidate.VramTotalMB ?? 0) > (best.VramTotalMB ?? 0))
                    {
                        best = candidate;
                    }
                }
                finally
                {
                    Marshal.Release(adapterPtr);
                }
            }

            return best;
        }
        finally
        {
            Marshal.Release(factoryPtr);
        }
    }

    private static GpuAdapterInfo? QueryPrimaryAdapterViaRegistry()
    {
        try
        {
            const string classKeyPath = @"SYSTEM\CurrentControlSet\Control\Class\{4d36e968-e325-11ce-bfc1-08002be10318}";
            using var root = Registry.LocalMachine.OpenSubKey(classKeyPath);
            if (root is null) return null;

            GpuAdapterInfo? best = null;
            foreach (var subName in root.GetSubKeyNames())
            {
                if (subName.Length != 4 || !subName.All(char.IsDigit)) continue;
                using var sub = root.OpenSubKey(subName);
                if (sub is null) continue;

                var desc = sub.GetValue("DriverDesc") as string;
                if (string.IsNullOrWhiteSpace(desc)) continue;
                if (desc.Contains("Basic Display", StringComparison.OrdinalIgnoreCase)) continue;

                long? totalMB = null;
                if (sub.GetValue("HardwareInformation.qwMemorySize") is long qwMem && qwMem > 0)
                {
                    totalMB = qwMem / (1024L * 1024L);
                }
                else if (sub.GetValue("HardwareInformation.MemorySize") is int iMem && iMem > 0)
                {
                    totalMB = (long)(uint)iMem / (1024L * 1024L);
                }

                var candidate = new GpuAdapterInfo(
                    Name: desc.Trim(),
                    VramTotalMB: totalMB,
                    LuidToken: null,
                    IsNvidia: desc.Contains("NVIDIA", StringComparison.OrdinalIgnoreCase));

                if (best is null || (candidate.VramTotalMB ?? 0) > (best.VramTotalMB ?? 0))
                {
                    best = candidate;
                }
            }

            return best;
        }
        catch
        {
            return null;
        }
    }

    [DllImport("dxgi.dll")]
    private static extern int CreateDXGIFactory1(ref Guid riid, out IntPtr ppFactory);

    [StructLayout(LayoutKind.Sequential, CharSet = CharSet.Unicode)]
    private unsafe struct DXGI_ADAPTER_DESC1
    {
        public fixed char Description[128];
        public uint VendorId;
        public uint DeviceId;
        public uint SubSysId;
        public uint Revision;
        public nuint DedicatedVideoMemory;
        public nuint DedicatedSystemMemory;
        public nuint SharedSystemMemory;
        public uint AdapterLuidLowPart;
        public int AdapterLuidHighPart;
        public uint Flags;
    }

    private sealed record GpuAdapterInfo(
        string? Name,
        long? VramTotalMB,
        string? LuidToken,
        bool IsNvidia);

    #endregion

    #region PDH (GPU Engine & GPU Adapter Memory)

    private const uint PdhFmtDouble = 0x00000200;
    private const uint PdhFmtNoCap100 = 0x00008000;
    private const uint PdhMoreData = 0x800007D2;
    private const uint PdhCstatusValidData = 0x00000000;
    private const uint PdhCstatusNewData = 0x00000001;

    private void EnsurePdhOpen()
    {
        if (_pdhQuery != IntPtr.Zero)
        {
            return;
        }

        var status = PdhOpenQueryW(null, IntPtr.Zero, out _pdhQuery);
        if (status != 0)
        {
            _pdhQuery = IntPtr.Zero;
            throw new InvalidOperationException($"PdhOpenQueryW failed: 0x{status:X8}");
        }

        // Wildcard counters capture dynamic PIDs automatically on every PdhCollectQueryData
        var s1 = PdhAddEnglishCounterW(_pdhQuery, @"\GPU Engine(*engtype_3D)\Utilization Percentage", IntPtr.Zero, out _pdhEngineCounter);
        if (s1 != 0)
        {
            _pdhEngineCounter = IntPtr.Zero;
        }

        var s2 = PdhAddEnglishCounterW(_pdhQuery, @"\GPU Adapter Memory(*)\Dedicated Usage", IntPtr.Zero, out _pdhVramCounter);
        if (s2 != 0)
        {
            _pdhVramCounter = IntPtr.Zero;
        }

        if (_pdhEngineCounter == IntPtr.Zero && _pdhVramCounter == IntPtr.Zero)
        {
            ClosePdh();
            throw new InvalidOperationException($"GPU PDH counters unavailable (engine=0x{s1:X8}, vram=0x{s2:X8})");
        }
    }

    private void ReadPdhGpuCounters(out double? usage, out long? vramUsedMB)
    {
        usage = null;
        vramUsedMB = null;

        EnsurePdhOpen();

        var collectStatus = PdhCollectQueryData(_pdhQuery);
        if (collectStatus != 0)
        {
            throw new InvalidOperationException($"PdhCollectQueryData failed: 0x{collectStatus:X8}");
        }

        // Rate counters (GPU Engine Utilization Percentage) need two samples before returning valid values
        if (!_pdhHasBaseline)
        {
            _pdhHasBaseline = true;
            if (_pdhVramCounter != IntPtr.Zero)
            {
                vramUsedMB = ReadVramUsedMB();
            }
            return;
        }

        if (_pdhEngineCounter != IntPtr.Zero)
        {
            var samples = ReadPdhDoubleArray(_pdhEngineCounter);
            usage = MetricsCalculators.AggregateGpu3DEngineUsage(samples, _adapterInfo?.LuidToken)
                ?? MetricsCalculators.AggregateGpu3DEngineUsage(samples, luidFilter: null);
        }

        if (_pdhVramCounter != IntPtr.Zero)
        {
            vramUsedMB = ReadVramUsedMB();
        }
    }

    private long? ReadVramUsedMB()
    {
        var samples = ReadPdhDoubleArray(_pdhVramCounter);
        var luid = _adapterInfo?.LuidToken;

        double? matchedBytes = null;
        if (!string.IsNullOrEmpty(luid))
        {
            foreach (var s in samples)
            {
                if (s.InstanceName.Contains(luid, StringComparison.OrdinalIgnoreCase) && s.Value >= 0)
                {
                    matchedBytes = Math.Max(matchedBytes ?? 0.0, s.Value);
                }
            }
        }

        if (matchedBytes is null)
        {
            foreach (var s in samples)
            {
                if (s.Value >= 0)
                {
                    matchedBytes = Math.Max(matchedBytes ?? 0.0, s.Value);
                }
            }
        }

        return matchedBytes is double bytes
            ? (long)(bytes / (1024.0 * 1024.0))
            : null;
    }

    private static List<GpuEngineSample> ReadPdhDoubleArray(IntPtr counter)
    {
        var results = new List<GpuEngineSample>();
        uint bufferSize = 0;
        uint itemCount = 0;

        var status = PdhGetFormattedCounterArrayW(
            counter,
            PdhFmtDouble | PdhFmtNoCap100,
            ref bufferSize,
            out itemCount,
            IntPtr.Zero);

        if (status != PdhMoreData || bufferSize == 0 || itemCount == 0)
        {
            return results;
        }

        var buffer = Marshal.AllocHGlobal((int)bufferSize);
        try
        {
            status = PdhGetFormattedCounterArrayW(
                counter,
                PdhFmtDouble | PdhFmtNoCap100,
                ref bufferSize,
                out itemCount,
                buffer);

            if (status != 0)
            {
                return results;
            }

            var itemSize = Marshal.SizeOf<PDH_FMT_COUNTERVALUE_ITEM_W>();
            for (var i = 0; i < itemCount; i++)
            {
                var itemPtr = IntPtr.Add(buffer, i * itemSize);
                var item = Marshal.PtrToStructure<PDH_FMT_COUNTERVALUE_ITEM_W>(itemPtr);
                if (item.FmtValue.CStatus != PdhCstatusValidData && item.FmtValue.CStatus != PdhCstatusNewData)
                {
                    continue;
                }

                var name = Marshal.PtrToStringUni(item.szName) ?? string.Empty;
                results.Add(new GpuEngineSample(name, item.FmtValue.doubleValue));
            }
        }
        finally
        {
            Marshal.FreeHGlobal(buffer);
        }

        return results;
    }

    private void ClosePdh()
    {
        if (_pdhQuery != IntPtr.Zero)
        {
            PdhCloseQuery(_pdhQuery);
            _pdhQuery = IntPtr.Zero;
            _pdhEngineCounter = IntPtr.Zero;
            _pdhVramCounter = IntPtr.Zero;
            _pdhHasBaseline = false;
        }
    }

    [StructLayout(LayoutKind.Sequential)]
    private struct PDH_FMT_COUNTERVALUE_DOUBLE
    {
        public uint CStatus;
        public double doubleValue;
    }

    [StructLayout(LayoutKind.Sequential)]
    private struct PDH_FMT_COUNTERVALUE_ITEM_W
    {
        public IntPtr szName;
        public PDH_FMT_COUNTERVALUE_DOUBLE FmtValue;
    }

    [DllImport("pdh.dll", CharSet = CharSet.Unicode)]
    private static extern uint PdhOpenQueryW(string? szDataSource, IntPtr dwUserData, out IntPtr phQuery);

    [DllImport("pdh.dll", CharSet = CharSet.Unicode)]
    private static extern uint PdhAddEnglishCounterW(IntPtr hQuery, string szFullCounterPath, IntPtr dwUserData, out IntPtr phCounter);

    [DllImport("pdh.dll")]
    private static extern uint PdhCollectQueryData(IntPtr hQuery);

    [DllImport("pdh.dll", CharSet = CharSet.Unicode)]
    private static extern uint PdhGetFormattedCounterArrayW(
        IntPtr hCounter,
        uint dwFormat,
        ref uint lpdwBufferSize,
        out uint lpdwItemCount,
        IntPtr itemBuffer);

    [DllImport("pdh.dll")]
    private static extern uint PdhCloseQuery(IntPtr hQuery);

    #endregion

    #region NVML (Optional NVIDIA GPU Temperature)

    private const uint NvmlSuccess = 0;
    private const uint NvmlTemperatureGpu = 0;

    [UnmanagedFunctionPointer(CallingConvention.Cdecl)]
    private delegate uint NvmlInitDelegate();

    [UnmanagedFunctionPointer(CallingConvention.Cdecl)]
    private delegate uint NvmlShutdownDelegate();

    [UnmanagedFunctionPointer(CallingConvention.Cdecl)]
    private delegate uint NvmlGetHandleByIndexDelegate(uint index, out IntPtr device);

    [UnmanagedFunctionPointer(CallingConvention.Cdecl)]
    private delegate uint NvmlGetTempDelegate(IntPtr device, uint sensorType, out uint temp);

    private double? ReadNvidiaTemperature()
    {
        if (!_nvmlAttempted)
        {
            _nvmlAttempted = true;
            TryInitializeNvml();
        }

        if (!_nvmlInitialized || _nvmlGetTemp is null || _nvmlDeviceHandle == IntPtr.Zero)
        {
            return null;
        }

        var rc = _nvmlGetTemp(_nvmlDeviceHandle, NvmlTemperatureGpu, out var temp);
        if (rc != NvmlSuccess)
        {
            return null;
        }

        return Math.Round((double)temp, 1);
    }

    private void TryInitializeNvml()
    {
        var paths = new[]
        {
            "nvml.dll",
            Path.Combine(Environment.GetFolderPath(Environment.SpecialFolder.ProgramFiles), "NVIDIA Corporation", "NVSMI", "nvml.dll"),
        };

        foreach (var path in paths)
        {
            if (NativeLibrary.TryLoad(path, out _nvmlLib))
            {
                break;
            }
        }

        if (_nvmlLib == IntPtr.Zero)
        {
            return;
        }

        if (!NativeLibrary.TryGetExport(_nvmlLib, "nvmlInit_v2", out var initPtr) ||
            !NativeLibrary.TryGetExport(_nvmlLib, "nvmlDeviceGetHandleByIndex_v2", out var handlePtr) ||
            !NativeLibrary.TryGetExport(_nvmlLib, "nvmlDeviceGetTemperature", out var tempPtr) ||
            !NativeLibrary.TryGetExport(_nvmlLib, "nvmlShutdown", out var shutdownPtr))
        {
            CloseNvml();
            return;
        }

        var init = Marshal.GetDelegateForFunctionPointer<NvmlInitDelegate>(initPtr);
        var getHandle = Marshal.GetDelegateForFunctionPointer<NvmlGetHandleByIndexDelegate>(handlePtr);
        _nvmlGetTemp = Marshal.GetDelegateForFunctionPointer<NvmlGetTempDelegate>(tempPtr);
        _nvmlShutdown = Marshal.GetDelegateForFunctionPointer<NvmlShutdownDelegate>(shutdownPtr);

        if (init() != NvmlSuccess)
        {
            CloseNvml();
            return;
        }

        if (getHandle(0, out _nvmlDeviceHandle) != NvmlSuccess || _nvmlDeviceHandle == IntPtr.Zero)
        {
            _nvmlShutdown();
            CloseNvml();
            return;
        }

        _nvmlInitialized = true;
    }

    private void CloseNvml()
    {
        if (_nvmlInitialized)
        {
            try { _nvmlShutdown?.Invoke(); } catch { /* ignore */ }
            _nvmlInitialized = false;
        }

        _nvmlDeviceHandle = IntPtr.Zero;
        _nvmlGetTemp = null;
        _nvmlShutdown = null;

        if (_nvmlLib != IntPtr.Zero)
        {
            NativeLibrary.Free(_nvmlLib);
            _nvmlLib = IntPtr.Zero;
        }
    }

    #endregion

    public void Dispose()
    {
        ClosePdh();
        CloseNvml();
    }
}
