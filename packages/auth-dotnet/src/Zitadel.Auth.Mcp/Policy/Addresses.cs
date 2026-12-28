using System.Text;
using System.Text.RegularExpressions;
using ModelContextProtocol.Server;

namespace Zitadel.Auth.Mcp;

/// <summary>Reading resource addresses the way a server would.</summary>
internal static partial class Addresses
{
    [GeneratedRegex(@"[\p{Cc}\\#]")]
    private static partial Regex Forbidden();
    [GeneratedRegex(@"^([^:/?#]+://)[^/?#]*@")]
    private static partial Regex UserInfo();
    [GeneratedRegex(@"\.*(?::(?=\z))?\z")]
    private static partial Regex TrailingDots();
    [GeneratedRegex(@"\.+(?=:\d+\z)")]
    private static partial Regex DotsBeforePort();
    [GeneratedRegex(@"\{([+#?&./;]?)[^}]*\}")]
    private static partial Regex Expression();

    [GeneratedRegex(@"^[a-z][a-z0-9+.-]*\z")]
    private static partial Regex SchemeName();

    public static bool ReadAsWritten(string address)
    {
        var colon = address.IndexOf(':');
        if (colon <= 0 || Forbidden().IsMatch(address)) return false;
        var scheme = address[..colon];
        if (!SchemeName().IsMatch(scheme)) return false;
        // Uri refuses percent-encoded hosts, which other schemes may have.
        if (scheme is "http" or "https" or "ws" or "wss" or "ftp" && !Uri.TryCreate(address, UriKind.Absolute, out _)) return false;
        var rest = address[(scheme.Length + 1)..];
        if (rest.StartsWith("//", StringComparison.Ordinal))
        {
            var end = rest.IndexOfAny(['/', '?'], 2);
            var host = end < 0 ? rest[2..] : rest[2..end];
            if (scheme is "http" or "https" or "ws" or "wss" or "file" && host != host.ToLowerInvariant()) return false;
            rest = rest[(2 + host.Length)..];
        }
        for (var at = address.IndexOf('%'); at >= 0; at = address.IndexOf('%', at + 1))
        {
            var code = at + 2 < address.Length && Uri.IsHexDigit(address[at + 1]) && Uri.IsHexDigit(address[at + 2])
                ? Convert.ToInt32(address.Substring(at + 1, 2), 16) : 0;
            if (code < 0x20 || code == 0x7f || (code < 128 && ("/\\%-._~".Contains((char)code) || char.IsAsciiLetterOrDigit((char)code)))) return false;
        }
        var segments = rest.Split('?')[0].Split('/');
        return segments.Select((s, i) => s is not ("." or "..") && (s.Length > 0 || i == 0 || i == segments.Length - 1)).All(ok => ok);
    }

    public static string Bare(string address)
    {
        var href = UserInfo().Replace(Uri.TryCreate(address, UriKind.Absolute, out var url) ? url.AbsoluteUri : address, "$1");
        var path = Uri.UnescapeDataString(href.Split('?')[0]);
        var colon = path.IndexOf(':') + 1;
        var segments = path[colon..].Split('/').Where(s => s is not ("" or "." or "..")).ToList();
        if (path[colon..].StartsWith("//", StringComparison.Ordinal) && segments.Count > 0)
            segments[0] = DotsBeforePort().Replace(TrailingDots().Replace(segments[0], "", 1), "");
        return path[..colon] + string.Join('/', segments);
    }

    /// <summary>
    /// Matches a resource URI template (RFC 6570). An address counts when the MCP SDK routes it to the
    /// template, or when the template can expand to it.
    /// </summary>
    public static Func<string, bool> Template(string template)
    {
        var pattern = new StringBuilder("^");
        var at = 0;
        foreach (Match found in Expression().Matches(template))
        {
            pattern.Append(Regex.Escape(template[at..found.Index]));
            pattern.Append(found.Groups[1].Value switch
            {
                "+" or "#" => ".+",
                "?" or "&" => "(?:[?&][^#]*)?",
                "/" => "(?:/[^/?#]+)+",
                "." => @"(?:\.[^/?#]+)+",
                ";" => "(?:;[^/?#]+)*",
                _ => "[^/?#]+",
            });
            at = found.Index + found.Length;
        }
        pattern.Append(Regex.Escape(template[at..])).Append(@"\z");
        var compiled = new Regex(pattern.ToString(), RegexOptions.None, TimeSpan.FromMilliseconds(100));
        var routed = Routed(template);
        return name =>
        {
            try { return name == template || compiled.IsMatch(name) || routed(name); }
            catch (RegexMatchTimeoutException) { return false; }
        };
    }

    private static Func<string, bool> Routed(string template)
    {
        try
        {
            var resource = McpServerResource.Create(() => "", new() { UriTemplate = template, Name = "template" });
            return resource.IsMatch;
        }
        catch (Exception error) when (error is ArgumentException or FormatException or InvalidOperationException)
        {
            // The server cannot serve a template that its SDK does not accept.
            return _ => false;
        }
    }
}
