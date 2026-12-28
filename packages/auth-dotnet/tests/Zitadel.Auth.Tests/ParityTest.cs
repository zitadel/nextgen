using System.Text.Json.Nodes;
using System.Text.RegularExpressions;
using Zitadel.Auth.AspNetCore;
using Zitadel.Auth.Mcp;

namespace Zitadel.Auth.Tests;

/// <summary>The public names and the shared values are those of auth-testdata/parity.json.</summary>
public class ParityTest
{
    private static readonly string Data = Path.GetDirectoryName(Vectors.Folder)!;

    private static JsonObject Parity => JsonNode.Parse(File.ReadAllText(Path.Combine(Data, "parity.json")))!.AsObject();

    [Fact]
    public void ThePublicNamesAreThoseOfTheParityFile()
    {
        // Until parity.json has the section, the one of this folder counts.
        var section = Parity["dotnet"] as JsonObject
            ?? JsonNode.Parse(File.ReadAllText(Path.Combine(Data, "..", "auth-dotnet", "parity-section.json")))!.AsObject();
        var listed = section.SelectMany(area => area.Value.Texts()).Order(StringComparer.Ordinal).ToList();
        var found = new[] { typeof(ZitadelAuth).Assembly, typeof(ZitadelPolicy).Assembly, typeof(ZitadelAuthenticationHandler).Assembly }
            .SelectMany(a => a.GetExportedTypes())
            .Where(t => !t.IsNested && t.Name.Contains("Zitadel", StringComparison.Ordinal))
            .Select(t => t.IsInterface ? $"{t.Name[1..]}Interface" : t.Name)
            .Order(StringComparer.Ordinal).ToList();
        Assert.Equal(listed, found);
    }

    [Fact]
    public void TheErrorCodesAreTheSharedOnes()
    {
        var codes = typeof(ZitadelErrorCode).GetFields().Select(f => (string)f.GetRawConstantValue()!).Order(StringComparer.Ordinal);
        Assert.Equal(Parity["shared"]!["errorCodes"].Texts().Order(StringComparer.Ordinal), codes);
    }

    [Fact]
    public void TheEnvironmentVariablesAreTheSharedOnes()
    {
        var source = File.ReadAllText(Path.Combine(Data, "..", "auth-dotnet", "src", "Zitadel.Auth", "Config", "Config.cs"));
        var found = Regex.Matches(source, "ZITADEL_[A-Z_]+").Select(m => m.Value).Distinct().Order(StringComparer.Ordinal);
        Assert.Equal(Parity["shared"]!["environment"].Texts().Order(StringComparer.Ordinal), found);
    }

    [Fact]
    public void TheSettingsAreTheSharedOnes()
    {
        var found = typeof(ZitadelAuthConfig).GetProperties().Where(p => p.CanWrite)
            .Select(p => char.ToLowerInvariant(p.Name[0]) + p.Name[1..]).Order(StringComparer.Ordinal);
        Assert.Equal(Parity["shared"]!["settings"].Texts().Order(StringComparer.Ordinal), found);
    }

    [Fact]
    public void TheCacheKeysAndCookiesAreTheSharedOnes()
    {
        var sources = string.Concat(Directory.GetFiles(Path.Combine(Data, "..", "auth-dotnet", "src"), "*.cs", SearchOption.AllDirectories)
            .Where(f => !f.Contains($"{Path.DirectorySeparatorChar}obj{Path.DirectorySeparatorChar}", StringComparison.Ordinal))
            .Select(File.ReadAllText));
        foreach (var key in Parity["shared"]!["cacheKeys"].Texts()) Assert.Contains(key, sources, StringComparison.Ordinal);
        foreach (var (name, cookie) in Parity["shared"]!["cookies"]!.AsObject())
            if (name is "session" or "attempt" or "logoutState") Assert.Contains(cookie.Text().Replace("__Host-", ""), sources, StringComparison.Ordinal);
    }
}
