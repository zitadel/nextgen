using System.Text.Json.Nodes;

namespace Zitadel.Auth.Tests;

public class FailureTest
{
    [Fact]
    public void ErrorVectors()
    {
        foreach (var one in Vectors.List("errors", "codes"))
        {
            var error = new ZitadelAuthException(one!["code"].Text());
            Assert.Equal(one["temporary"]!.GetValue<bool>(), error.Temporary);
            Assert.Equal(one["httpStatus"]!.GetValue<int>(), error.HttpStatus);
        }
        Ran.All("errors", "codes");
    }

    [Fact]
    public void ChallengeVectors()
    {
        var file = Vectors.Load("challenge");
        foreach (var one in file["build"]!.AsArray())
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
        }
        foreach (var one in file["read"]!.AsArray())
        {
            var found = ZitadelChallenge.Parse(one!["headers"].Texts());
            Assert.Equal(one["found"]!.GetValue<bool>(), found is not null);
            if (found is null || one["challenge"] is not JsonObject want) continue;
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
        }
        Ran.All("challenge", "build");
        Ran.All("challenge", "read");
    }
}
