using System.Net;
using System.Net.Sockets;

namespace Zitadel.Auth.Mcp;

/// <summary>Keeps requests away from private and special-purpose addresses.</summary>
internal static class ZitadelAddresses
{
    private static readonly (uint Start, int Length)[] Special =
    [
        .. new (string, int)[]
        {
            ("0.0.0.0", 8), ("10.0.0.0", 8), ("100.64.0.0", 10), ("127.0.0.0", 8), ("169.254.0.0", 16), ("172.16.0.0", 12),
            ("192.0.0.0", 24), ("192.0.2.0", 24), ("192.88.99.0", 24), ("192.168.0.0", 16), ("198.18.0.0", 15),
            ("198.51.100.0", 24), ("203.0.113.0", 24), ("224.0.0.0", 3),
        }.Select(s => (Four(s.Item1)!.Value, s.Item2)),
    ];

    private static uint? Four(string text)
    {
        var parts = text.Split('.');
        if (parts.Length != 4 || !parts.All(p => p.Length is > 0 and <= 3 && p.All(char.IsAsciiDigit) && int.Parse(p) < 256)) return null;
        return parts.Aggregate(0u, (value, part) => (value * 256) + uint.Parse(part));
    }

    public static bool IsPrivate(string address)
    {
        if (Four(address) is { } four) return Special.Any(s => (four >> (32 - s.Length)) == (s.Start >> (32 - s.Length)));
        if (!address.All(c => char.IsAsciiHexDigit(c) || c is ':' or '.') || !address.Contains(':')
            || !IPAddress.TryParse(address, out var six) || six.AddressFamily != AddressFamily.InterNetworkV6) return true;
        var bytes = six.GetAddressBytes();
        var first = (bytes[0] << 8) | bytes[1];
        var second = (bytes[2] << 8) | bytes[3];
        return first < 0x2000 || first > 0x3fff || (first == 0x2001 && (second < 0x200 || second == 0xdb8)) || first == 0x2002
            || (first == 0x3fff && second < 0x1000);
    }

    /// <summary>A handler that connects only to the public addresses it has checked, so a second lookup cannot change them.</summary>
    internal static SocketsHttpHandler CheckedHandler() => new()
    {
        AllowAutoRedirect = false,
        UseCookies = false,
        UseProxy = false,
        PooledConnectionLifetime = TimeSpan.FromSeconds(30),
        ConnectCallback = async (context, cancellationToken) =>
        {
            var found = await Dns.GetHostAddressesAsync(context.DnsEndPoint.Host, cancellationToken).ConfigureAwait(false);
            if (found.Length == 0 || found.Any(a => IsPrivate(a.ToString()))) throw new ZitadelAuthException(ZitadelErrorCode.ServerRefused);
            var socket = new Socket(SocketType.Stream, ProtocolType.Tcp) { NoDelay = true };
            try
            {
                await socket.ConnectAsync(found, context.DnsEndPoint.Port, cancellationToken).ConfigureAwait(false);
                return new NetworkStream(socket, ownsSocket: true);
            }
            catch
            {
                socket.Dispose();
                throw;
            }
        },
    };
}

/// <summary>The address that the MCP client checked, for a handler of the application.</summary>
public static class ZitadelPinnedAddress
{
    /// <summary>The request option that holds it. Connect to this address.</summary>
    public static readonly HttpRequestOptionsKey<System.Net.IPAddress> Option = new("Zitadel.Auth.PinnedAddress");
}
