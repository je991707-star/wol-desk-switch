using System.Diagnostics;

namespace WolAgent;

public sealed record PowerCommandResult(bool Succeeded, int ExitCode, string Message);

public static class PowerCommandRunner
{
    public static PowerCommandResult ShutdownIn10Seconds()
    {
        return RunShutdown("/s /t 10");
    }

    public static PowerCommandResult CancelShutdown()
    {
        return RunShutdown("/a");
    }

    private static PowerCommandResult RunShutdown(string arguments)
    {
        try
        {
            var startInfo = new ProcessStartInfo
            {
                FileName = Path.Combine(Environment.SystemDirectory, "shutdown.exe"),
                Arguments = arguments,
                UseShellExecute = false,
                CreateNoWindow = true,
                RedirectStandardOutput = true,
                RedirectStandardError = true,
            };

            using var process = Process.Start(startInfo);
            if (process is null)
            {
                return new PowerCommandResult(false, -1, "Failed to start shutdown.exe");
            }

            if (!process.WaitForExit(5_000))
            {
                return new PowerCommandResult(false, -1, "shutdown.exe timed out");
            }

            var output = process.StandardOutput.ReadToEnd().Trim();
            var error = process.StandardError.ReadToEnd().Trim();
            var message = !string.IsNullOrEmpty(error) ? error : output;
            return new PowerCommandResult(process.ExitCode == 0, process.ExitCode, message);
        }
        catch (Exception ex)
        {
            return new PowerCommandResult(false, -1, ex.Message);
        }
    }
}
