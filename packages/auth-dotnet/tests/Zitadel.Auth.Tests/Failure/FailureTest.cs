using System.Text.Json.Nodes;

namespace Zitadel.Auth.Tests;

public class FailureTest
{
    [Fact]
    public void ErrorVectors()
    {
        foreach (var (at, one) in Vectors.List("errors", "codes").Index())
        {
            var error = new ZitadelAuthException(one!["code"].Text());
            Assert.Equal(one["temporary"]!.GetValue<bool>(), error.Temporary);
            Assert.Equal(one["httpStatus"]!.GetValue<int>(), error.HttpStatus);
            Ran.Case("errors", "codes", at);
        }
    }

    [Fact]
    public void ChallengeVectors()
    {
        var file = Vectors.Load("challenge");
        foreach (var (at, one) in file["build"]!.AsArray().Index())
        {
            var fields = one!["challenge"]!.AsObject();
            string? Get(string name) => fields[name]?.ToString();
            IReadOnlyList<string>? List(string name) => fields[name] switch
            {
                JsonArray a => [.. a.Select(v => v.Text())],
                JsonValue v => v.ToString().Split(' '),
                _ => null,
            };
            var challenge = new ZitadelChallenge
            {
                Scheme = Get("scheme") ?? "Bearer",
                Realm = Get("realm"),
                Error = Get("error"),
                ErrorDescription = Get("errorDescription") ?? Get("error_description"),
                Scope = List("scope"),
                AcrValues = List("acrValues") ?? List("acr_values"),
                MaxAgeSeconds = long.TryParse(Get("maxAgeSeconds") ?? Get("maxAge") ?? Get("max_age"), out var age) ? age : null,
                ResourceMetadata = Get("resourceMetadata") ?? Get("resource_metadata"),
                Algs = List("algs"),
            };
            if (one["header"] is { } header) Assert.Equal(header.Text(), challenge.ToString());
            Ran.Case("challenge", "build", at);
        }
        foreach (var (at, one) in file["read"]!.AsArray().Index())
        {
            var found = ZitadelChallenge.Parse(one!["headers"].Texts());
            Assert.Equal(one["found"]!.GetValue<bool>(), found is not null);
            if (found is null || one["challenge"] is not JsonObject want) { Ran.Case("challenge", "read", at); continue; }
            foreach (var (name, value) in want)
            {
                var got = name.Replace("_", "").ToLowerInvariant() switch
                {
                    "scheme" => found.Scheme,
                    "realm" => found.Realm,
                    "error" => found.Error,
                    "errordescription" => found.ErrorDescription,
                    "scope" => string.Join(' ', found.Scope ?? []),
                    "acrvalues" => string.Join(' ', found.AcrValues ?? []),
                    "maxageseconds" or "maxage" => found.MaxAgeSeconds?.ToString(),
                    "resourcemetadata" => found.ResourceMetadata,
                    "algs" => string.Join(' ', found.Algs ?? []),
                    _ => throw new InvalidOperationException(name),
                };
                var expected = value is JsonArray a ? string.Join(' ', a.Select(v => v.Text())) : value?.ToString();
                Assert.Equal(expected, got);
            }
            Ran.Case("challenge", "read", at);
        }
    }

    [Fact]
    public void ErrorMatchesCodeAndCause()
    {
        var cause = new InvalidOperationException("x");
        var error = new ZitadelAuthException("config_invalid", "issuer", cause);
        Assert.Equal(("issuer", "config_invalid (issuer)", false), (error.Field, error.Message, error.Temporary));
        Assert.Same(cause, error.InnerException);
        var token = new ZitadelAuthException("token_invalid");
        Assert.True(ZitadelAuthException.Is(token, "token_invalid"));
        Assert.False(ZitadelAuthException.Is(token, "token_expired"));
        Assert.False(ZitadelAuthException.Is(cause, "token_invalid"));
    }

    [Fact]
    public void ErrorMessageHidesServerDescription() =>
        Assert.DoesNotContain("s3cret", new ZitadelAuthException("server_refused", serverDescription: "s3cret").Message, StringComparison.Ordinal);

    [Fact]
    public void Codes()
    {
        var codes = typeof(ZitadelErrorCode).GetFields().Select(f => (string)f.GetRawConstantValue()!).Distinct().ToList();
        Assert.Equal(20, codes.Count);
        foreach (var code in new[] { "credential_failed", "server_unavailable", "store_unavailable", "try_again" })
            Assert.True(new ZitadelAuthException(code).Temporary);
        foreach (var (code, status, temporary) in new[]
        {
            ("callback_invalid", 400, false), ("token_expired", 401, false), ("permission_missing", 403, false),
            ("config_invalid", 500, false), ("server_refused", 502, false), ("try_again", 503, true), ("store_unavailable", 503, true),
        })
        {
            var error = new ZitadelAuthException(code);
            Assert.Equal((status, temporary), (error.HttpStatus, error.Temporary));
        }
    }

    [Fact]
    public void CodeOf()
    {
        Exception error = new ZitadelAuthException("login_refused");
        Assert.Equal("login_refused", (error as ZitadelAuthException)?.Code);
        Assert.Null((new InvalidOperationException("x") as Exception as ZitadelAuthException)?.Code);
    }

    [Fact]
    public async Task ProblemWrite()
    {
        using var response = new ZitadelProblem("Closed", 409).ToResponse();
        Assert.Equal((409, "application/problem+json"), ((int)response.StatusCode, response.Content.Headers.ContentType!.ToString()));
        Assert.Equal("""{"title":"Closed","status":409}""", await response.Content.ReadAsStringAsync(TestContext.Current.CancellationToken));
        foreach (var status in new[] { 200, 600 }) Support.Field("status", () => new ZitadelProblem("x", status));
        var extended = new ZitadelProblem("Closed", 409, extensions: new Dictionary<string, object?> { ["status"] = 200, ["order"] = "1" }).ToJson();
        Assert.True(JsonNode.DeepEquals(JsonNode.Parse("""{"title":"Closed","status":409,"order":"1"}"""), JsonNode.Parse(extended)), extended);
    }

    [Fact]
    public void ChallengeRoundTrip()
    {
        var made = new ZitadelChallenge { Error = "insufficient_scope", Scope = ["a"], Realm = "x \"y\"" };
        var read = ZitadelChallenge.Parse(made.ToString())!;
        Assert.Equal((made.Error, made.Realm, "a"), (read.Error, read.Realm, read.Scope!.Single()));
        made = new()
        {
            Error = "insufficient_user_authentication",
            ErrorDescription = "say \"hi\"",
            Scope = ["a", "b"],
            AcrValues = ["mfa"],
            MaxAgeSeconds = 300,
            ResourceMetadata = "https://x/.well-known/oauth-protected-resource",
        };
        Assert.Equal(made.ToString(), ZitadelChallenge.Parse(made.ToString())!.ToString());
    }

    [Fact]
    public void ChallengeCannotInjectHeaderLines()
    {
        Assert.Equal("Bearer error=\"ab\"", new ZitadelChallenge { Error = "a\r\nb" }.ToString());
        var realm = new ZitadelChallenge { Realm = "a\r\nX: y" }.ToString();
        Assert.DoesNotContain('\r', realm);
        Assert.DoesNotContain('\n', realm);
    }

    [Fact]
    public void ParseChallengeWithoutBearer()
    {
        Assert.Equal(60, ZitadelChallenge.Parse("DPoP max_age=60")!.MaxAgeSeconds);
        Assert.Equal("Bearer", ZitadelChallenge.Parse("Basic x", "Bearer")!.ToString());
        Assert.Null(ZitadelChallenge.Parse("Basic x"));
        foreach (var header in new[] { "Bearer " + new string('-', 200_000), "Bearer " + string.Concat(Enumerable.Repeat("a=\"\\", 50_000)) })
        {
            var clock = System.Diagnostics.Stopwatch.StartNew();
            Assert.Null(ZitadelChallenge.Parse(header)?.Error);
            Assert.True(clock.ElapsedMilliseconds < 1000);
        }
    }

    [Fact]
    public void ADPoPChallengeNamesTheAlgorithms()
    {
        var header = new ZitadelChallenge { Scheme = "DPoP", ResourceMetadata = "https://a.example/m", Algs = ["ES256", "EdDSA"] }.ToString();
        Assert.Equal("DPoP resource_metadata=\"https://a.example/m\", algs=\"ES256 EdDSA\"", header);
        Assert.Equal(["ES256", "EdDSA"], ZitadelChallenge.Parse(header)!.Algs!);
    }
}
