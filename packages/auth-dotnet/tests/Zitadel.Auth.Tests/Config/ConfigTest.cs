using System.Text.Json.Nodes;

namespace Zitadel.Auth.Tests;

public class ConfigTest
{
    private static ZitadelAuthConfig Base => new()
    {
        Issuer = "https://id.example.com",
        ClientId = "app",
        RedirectUrl = "https://app.example.com/cb",
        Secrets = [ZitadelSecret.From(new string('s', 32))],
        Lifetime = new(TimeSpan.FromHours(1), TimeSpan.FromDays(1))
    };

    [Fact]
    public void LoginPathVectors()
    {
        var file = Vectors.Load("hosted")["loginPaths"]!;
        foreach (var path in file["valid"].Texts()) Assert.Equal(path, (Base with { LoginPath = path }).Check().LoginPath);
        // Empty means the default.
        foreach (var path in file["invalid"].Texts().Where(p => p != ""))
        {
            Assert.Equal("config_invalid", Assert.Throws<ZitadelAuthException>(() => (Base with { LoginPath = path }).Check()).Code);
            Assert.Null(ZitadelAuthConfig.LocalPath(path));
        }
        Ran.All("hosted", "loginPaths.valid");
        Ran.All("hosted", "loginPaths.invalid");
    }

    internal static ZitadelSignInOptions Options(JsonNode node) => new(node["accountName"]?.GetValue<string>(),
        node["flowPurpose"]?.GetValue<string>(), node["teamId"]?.GetValue<string>());

    [Fact]
    public void SignInOptionVectors()
    {
        var file = Vectors.Load("hosted")["signInOptions"]!;
        foreach (var one in file["valid"]!.AsArray()) Options(one!).Check();
        foreach (var one in file["invalid"]!.AsArray())
            Assert.Equal("config_invalid", Assert.Throws<ZitadelAuthException>(() => Options(one!).Check()).Code);
        Ran.All("hosted", "signInOptions.valid");
        Ran.All("hosted", "signInOptions.invalid");
    }
}
