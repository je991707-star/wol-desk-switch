using System.Net;
using System.Security.Cryptography;
using System.Text;
using System.Text.Json.Serialization;
using WolAgent;
using WolAgent.Metrics;

// Set ContentRootPath explicitly so Windows Service (cwd = System32) loads appsettings.json next to WolAgent.exe.
var builder = WebApplication.CreateBuilder(new WebApplicationOptions
{
    Args = args,
    ContentRootPath = AppContext.BaseDirectory,
});

builder.Host.UseWindowsService(options =>
{
    options.ServiceName = "WolAgent";
});

builder.Services.ConfigureHttpJsonOptions(options =>
{
    options.SerializerOptions.DefaultIgnoreCondition = JsonIgnoreCondition.Never;
});

builder.Services.AddSingleton<MetricsSamplerService>();
builder.Services.AddHostedService(sp => sp.GetRequiredService<MetricsSamplerService>());

var configuredPort = builder.Configuration.GetValue<int?>("Port") ?? 47800;

builder.WebHost.ConfigureKestrel(options =>
{
    options.Listen(IPAddress.Any, configuredPort);
});

var app = builder.Build();
var logger = app.Logger;

logger.LogInformation("WolAgent starting on 0.0.0.0:{Port} (passive HTTP only, no broadcasts).", configuredPort);

bool IsAuthorized(HttpContext context)
{
    // Prefer ApiKey; fall back to legacy Token key if an older appsettings.json has not yet migrated.
    var expectedKey = app.Configuration["ApiKey"]?.Trim();
    if (string.IsNullOrEmpty(expectedKey))
    {
        expectedKey = app.Configuration["Token"]?.Trim();
    }
    if (string.IsNullOrEmpty(expectedKey))
    {
        return false;
    }

    string? providedKey = null;
    if (context.Request.Headers.TryGetValue("X-API-Key", out var apiKeyHeader))
    {
        providedKey = apiKeyHeader.ToString().Trim();
    }
    else if (context.Request.Headers.TryGetValue("X-Token", out var legacyTokenHeader))
    {
        providedKey = legacyTokenHeader.ToString().Trim();
    }

    if (string.IsNullOrEmpty(providedKey))
    {
        return false;
    }

    var expectedBytes = Encoding.UTF8.GetBytes(expectedKey);
    var providedBytes = Encoding.UTF8.GetBytes(providedKey);
    return expectedBytes.Length == providedBytes.Length &&
           CryptographicOperations.FixedTimeEquals(expectedBytes, providedBytes);
}

app.MapGet("/health", () =>
{
    var configuredMac = app.Configuration["Mac"];
    var mac = NetworkMacResolver.Resolve(configuredMac);
    var uptimeSec = Environment.TickCount64 / 1000L;

    return Results.Ok(new HealthResponse(
        Hostname: Environment.MachineName,
        Mac: mac,
        UptimeSec: uptimeSec));
});

app.MapGet("/metrics", async (HttpContext context, MetricsSamplerService sampler, CancellationToken ct) =>
{
    if (!IsAuthorized(context))
    {
        logger.LogWarning("Rejected unauthorized GET /metrics from {RemoteIp}", context.Connection.RemoteIpAddress);
        return Results.Unauthorized();
    }

    var snapshot = await sampler.GetSnapshotAsync(ct);
    return Results.Ok(snapshot);
});

app.MapPost("/power/shutdown", (HttpContext context) =>
{
    if (!IsAuthorized(context))
    {
        logger.LogWarning("Rejected unauthorized POST /power/shutdown from {RemoteIp}", context.Connection.RemoteIpAddress);
        return Results.Unauthorized();
    }

    logger.LogInformation("Authorized POST /power/shutdown from {RemoteIp}; scheduling shutdown in 10s.", context.Connection.RemoteIpAddress);
    var result = PowerCommandRunner.ShutdownIn10Seconds();
    if (!result.Succeeded)
    {
        logger.LogError("shutdown /s /t 10 failed (exit {ExitCode}): {Message}", result.ExitCode, result.Message);
        return Results.Problem(
            title: "Failed to schedule shutdown",
            detail: result.Message,
            statusCode: StatusCodes.Status500InternalServerError);
    }

    return Results.Ok(new { status = "shutting_down", delaySec = 10 });
});

app.MapPost("/power/cancel", (HttpContext context) =>
{
    if (!IsAuthorized(context))
    {
        logger.LogWarning("Rejected unauthorized POST /power/cancel from {RemoteIp}", context.Connection.RemoteIpAddress);
        return Results.Unauthorized();
    }

    logger.LogInformation("Authorized POST /power/cancel from {RemoteIp}; cancelling scheduled shutdown.", context.Connection.RemoteIpAddress);
    var result = PowerCommandRunner.CancelShutdown();
    if (!result.Succeeded)
    {
        logger.LogWarning("shutdown /a returned exit {ExitCode}: {Message}", result.ExitCode, result.Message);
        return Results.Ok(new { status = "no_pending_shutdown", exitCode = result.ExitCode, message = result.Message });
    }

    return Results.Ok(new { status = "cancelled" });
});

app.Run();

public sealed record HealthResponse(string Hostname, string Mac, long UptimeSec);
