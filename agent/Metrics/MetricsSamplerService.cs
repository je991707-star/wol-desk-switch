using System.Collections.Concurrent;
using System.Diagnostics;
using System.Runtime.Versioning;

namespace WolAgent.Metrics;

/// <summary>
/// On-demand 1-second background metrics sampler.
/// Pauses sampling automatically if no /metrics request arrived in the past 30 seconds;
/// resumes immediately when a /metrics request arrives, waiting up to 1.5 seconds for the first fresh snapshot.
/// </summary>
[SupportedOSPlatform("windows")]
public sealed class MetricsSamplerService : BackgroundService
{
    public static readonly TimeSpan SampleInterval = TimeSpan.FromSeconds(1);
    public static readonly TimeSpan IdlePauseThreshold = TimeSpan.FromSeconds(30);
    public static readonly TimeSpan FirstSampleWaitTimeout = TimeSpan.FromMilliseconds(1500);
    private static readonly TimeSpan WarmupBaselineDelay = TimeSpan.FromMilliseconds(250);
    private static readonly TimeSpan ErrorLogThrottleInterval = TimeSpan.FromMinutes(5);

    private readonly IConfiguration _configuration;
    private readonly ILogger<MetricsSamplerService> _logger;
    private readonly Win32SystemProbes _systemProbes = new();
    private readonly GpuProbe _gpuProbe = new();
    private readonly ConcurrentDictionary<string, DateTimeOffset> _lastErrorLoggedAt = new();

    private readonly SemaphoreSlim _wakeSignal = new(0, 1);
    private readonly object _stateLock = new();

    private long _lastRequestTimestampTicks;
    private volatile MetricsSnapshot? _latestSnapshot;
    private TaskCompletionSource<MetricsSnapshot>? _firstFreshSampleTcs;
    private bool _isActiveSampling;

    public MetricsSamplerService(
        IConfiguration configuration,
        ILogger<MetricsSamplerService> logger)
    {
        _configuration = configuration;
        _logger = logger;
    }

    public async Task<MetricsSnapshot> GetSnapshotAsync(CancellationToken cancellationToken)
    {
        Task<MetricsSnapshot>? waitTask = null;

        lock (_stateLock)
        {
            _lastRequestTimestampTicks = Stopwatch.GetTimestamp();
            if (!_isActiveSampling || _latestSnapshot is null)
            {
                _firstFreshSampleTcs ??= new TaskCompletionSource<MetricsSnapshot>(
                    TaskCreationOptions.RunContinuationsAsynchronously);
                waitTask = _firstFreshSampleTcs.Task;
                SignalWake();
            }
        }

        if (waitTask is not null)
        {
            using var timeoutCts = CancellationTokenSource.CreateLinkedTokenSource(cancellationToken);
            timeoutCts.CancelAfter(FirstSampleWaitTimeout);
            try
            {
                return await waitTask.WaitAsync(timeoutCts.Token);
            }
            catch (OperationCanceledException) when (!cancellationToken.IsCancellationRequested)
            {
                // Timed out after 1.5s; return latest available or minimal snapshot
            }
        }

        return _latestSnapshot ?? BuildFallbackSnapshot();
    }

    protected override async Task ExecuteAsync(CancellationToken stoppingToken)
    {
        try
        {
            while (!stoppingToken.IsCancellationRequested)
            {
                await _wakeSignal.WaitAsync(stoppingToken);
                if (!HasRecentRequest())
                {
                    continue;
                }

                await RunActiveSamplingLoopAsync(stoppingToken);
            }
        }
        catch (OperationCanceledException) when (stoppingToken.IsCancellationRequested)
        {
            // Normal shutdown
        }
        finally
        {
            _gpuProbe.Dispose();
        }
    }

    private async Task RunActiveSamplingLoopAsync(CancellationToken stoppingToken)
    {
        _logger.LogInformation("MetricsSamplerService resumed on-demand sampling.");
        lock (_stateLock)
        {
            _isActiveSampling = true;
        }

        _systemProbes.ResetDeltas();
        _gpuProbe.ResetSamplingState();

        // Prime delta-based probes (CPU, network, PDH GPU engine) and wait briefly
        // so the very first /metrics response already contains valid percentages & rates.
        CaptureSnapshot();
        await Task.Delay(WarmupBaselineDelay, stoppingToken);

        while (!stoppingToken.IsCancellationRequested && HasRecentRequest())
        {
            var snapshot = CaptureSnapshot();
            _latestSnapshot = snapshot;

            TaskCompletionSource<MetricsSnapshot>? waiterToComplete;
            lock (_stateLock)
            {
                waiterToComplete = _firstFreshSampleTcs;
                _firstFreshSampleTcs = null;
            }
            waiterToComplete?.TrySetResult(snapshot);

            await Task.Delay(SampleInterval, stoppingToken);
        }

        lock (_stateLock)
        {
            _isActiveSampling = false;
            _latestSnapshot = null;
        }

        _logger.LogInformation("MetricsSamplerService paused after 30s without /metrics requests.");
    }

    private MetricsSnapshot CaptureSnapshot()
    {
        var configuredMac = _configuration["Mac"];

        CpuMetrics? cpu = null;
        try
        {
            cpu = _systemProbes.ReadCpu();
        }
        catch (Exception ex)
        {
            LogThrottledError("cpu", ex);
        }

        MemMetrics? mem = null;
        try
        {
            mem = _systemProbes.ReadMemory();
        }
        catch (Exception ex)
        {
            LogThrottledError("mem", ex);
        }

        GpuMetrics? gpu = null;
        try
        {
            gpu = _gpuProbe.ReadGpu(LogThrottledError);
        }
        catch (Exception ex)
        {
            LogThrottledError("gpu", ex);
        }

        IReadOnlyList<DiskMetrics>? disks = null;
        try
        {
            disks = _systemProbes.ReadDisks();
        }
        catch (Exception ex)
        {
            LogThrottledError("disks", ex);
        }

        NetMetrics? net = null;
        try
        {
            net = _systemProbes.ReadNetwork(configuredMac);
        }
        catch (Exception ex)
        {
            LogThrottledError("net", ex);
        }

        return new MetricsSnapshot(
            Ts: DateTimeOffset.UtcNow.ToString("yyyy-MM-ddTHH:mm:ssZ"),
            Cpu: cpu,
            Mem: mem,
            Gpu: gpu,
            Disks: disks,
            Net: net,
            UptimeSec: Environment.TickCount64 / 1000L);
    }

    private MetricsSnapshot BuildFallbackSnapshot()
    {
        return new MetricsSnapshot(
            Ts: DateTimeOffset.UtcNow.ToString("yyyy-MM-ddTHH:mm:ssZ"),
            Cpu: null,
            Mem: null,
            Gpu: null,
            Disks: null,
            Net: null,
            UptimeSec: Environment.TickCount64 / 1000L);
    }

    private bool HasRecentRequest()
    {
        long lastTicks;
        lock (_stateLock)
        {
            lastTicks = _lastRequestTimestampTicks;
        }

        if (lastTicks == 0)
        {
            return false;
        }

        var elapsedSec = (double)(Stopwatch.GetTimestamp() - lastTicks) / Stopwatch.Frequency;
        return elapsedSec < IdlePauseThreshold.TotalSeconds;
    }

    private void SignalWake()
    {
        if (_wakeSignal.CurrentCount == 0)
        {
            try { _wakeSignal.Release(); } catch (SemaphoreFullException) { }
        }
    }

    private void LogThrottledError(string sourceKey, Exception ex)
    {
        var now = DateTimeOffset.UtcNow;
        var shouldLog = true;
        _lastErrorLoggedAt.AddOrUpdate(
            sourceKey,
            now,
            (_, previous) =>
            {
                if (now - previous < ErrorLogThrottleInterval)
                {
                    shouldLog = false;
                    return previous;
                }
                return now;
            });

        if (shouldLog)
        {
            _logger.LogWarning(ex, "Metrics probe '{Source}' failed (throttled every {Minutes}m).", sourceKey, ErrorLogThrottleInterval.TotalMinutes);
        }
    }
}
