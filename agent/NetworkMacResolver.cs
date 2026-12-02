using System.Net;
using System.Net.NetworkInformation;
using System.Net.Sockets;

namespace WolAgent;

public static class NetworkMacResolver
{
    private static readonly string[] VirtualAdapterKeywords =
    [
        "virtual",
        "hyper-v",
        "vethernet",
        "vmware",
        "virtualbox",
        "wsl",
        "docker",
        "tap-",
        "tun",
        "tailscale",
        "zerotier",
        "wireguard",
        "vpn",
        "bluetooth",
        "npcap",
        "loopback",
        "teredo",
        "isatap",
    ];

    public static string Resolve(string? configuredMac)
    {
        if (!string.IsNullOrWhiteSpace(configuredMac))
        {
            var normalized = NormalizeMac(configuredMac);
            if (normalized is not null)
            {
                return normalized;
            }
        }

        var physicalNic = NetworkInterface.GetAllNetworkInterfaces()
            .Where(IsCandidatePhysicalEthernet)
            .OrderByDescending(HasNonZeroIpv4Gateway)
            .FirstOrDefault();

        if (physicalNic is null)
        {
            return string.Empty;
        }

        return FormatBytes(physicalNic.GetPhysicalAddress().GetAddressBytes());
    }

    public static string? NormalizeMac(string input)
    {
        var trimmed = input.Trim();
        var sep = trimmed.Contains(':') ? ':' : trimmed.Contains('-') ? '-' : '\0';
        if (sep == '\0') return null;
        if (trimmed.Contains(':') && trimmed.Contains('-')) return null;

        var parts = trimmed.Split(sep);
        if (parts.Length != 6) return null;

        var bytes = new byte[6];
        for (var i = 0; i < 6; i++)
        {
            if (parts[i].Length is < 1 or > 2) return null;
            if (!byte.TryParse(parts[i], System.Globalization.NumberStyles.HexNumber, null, out bytes[i]))
            {
                return null;
            }
        }

        return FormatBytes(bytes);
    }

    private static bool IsCandidatePhysicalEthernet(NetworkInterface nic)
    {
        if (nic.OperationalStatus != OperationalStatus.Up) return false;
        if (nic.NetworkInterfaceType != NetworkInterfaceType.Ethernet) return false;

        var bytes = nic.GetPhysicalAddress().GetAddressBytes();
        if (bytes.Length != 6 || bytes.All(b => b == 0)) return false;

        var nameAndDesc = $"{nic.Name} {nic.Description}".ToLowerInvariant();
        if (VirtualAdapterKeywords.Any(keyword => nameAndDesc.Contains(keyword, StringComparison.Ordinal)))
        {
            return false;
        }

        return HasNonZeroIpv4Gateway(nic);
    }

    private static bool HasNonZeroIpv4Gateway(NetworkInterface nic)
    {
        try
        {
            return nic.GetIPProperties().GatewayAddresses.Any(g =>
                g.Address.AddressFamily == AddressFamily.InterNetwork &&
                !IPAddress.Any.Equals(g.Address));
        }
        catch
        {
            return false;
        }
    }

    private static string FormatBytes(byte[] bytes)
    {
        return string.Join(":", bytes.Select(b => b.ToString("X2")));
    }
}
