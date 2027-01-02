using System.Text.Json;

namespace Zitadel.Auth.Tests;

public class SecretTest
{
    [Fact]
    public void RefusesAnEmptyValue() => Support.Field("secret", () => ZitadelSecret.From(""));

    [Fact]
    public void RefusesEmptyTokens()
    {
        Support.Code("config_invalid", () => ZitadelAccessToken.From(""));
        Support.Code("config_invalid", () => ZitadelRefreshToken.From(""));
        Support.Code("config_invalid", () => ZitadelIdToken.From(""));
    }

    [Fact]
    public void HidesTheValueOfEachKindOnEveryPath()
    {
        foreach (var secret in new[] { ZitadelSecret.From("s3cret"), ZitadelAccessToken.From("s3cret") })
        {
            Assert.DoesNotContain("s3cret", $"{secret} {JsonSerializer.Serialize<object>(new { secret })}", StringComparison.Ordinal);
            Assert.Equal("s3cret", secret.Reveal());
        }
    }
}
