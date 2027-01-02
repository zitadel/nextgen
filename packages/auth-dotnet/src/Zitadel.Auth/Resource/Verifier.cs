using System.Text.Json;

namespace Zitadel.Auth;

/// <summary>Verifies a JWT access token with the keys of the issuer.</summary>
public sealed class ZitadelLocalVerifier(Func<CancellationToken, Task<ZitadelKeySet>> keys, IZitadelDialect dialect,
    IZitadelClock? clock = null, TimeSpan? leeway = null, IReadOnlyList<IZitadelAlgorithm>? algorithms = null) : IZitadelTokenVerifier
{
    private readonly ZitadelJwt _jwt = new(algorithms, clock, leeway);

    public async Task<ZitadelPrincipal> VerifyAsync(ZitadelAccessToken token, ZitadelExpectation want, CancellationToken cancellationToken = default)
    {
        want.Check();
        var set = await keys(cancellationToken).ConfigureAwait(false);
        RequireAccessToken(token.Reveal(), want.TokenType);
        return await Telemetry.Observe(ZitadelAttributes.SpanTokenVerify, async activity =>
        {
            var claims = await _jwt.VerifyAsync(token.Reveal(), set.KeysAsync,
                new ZitadelJwtExpectation(want.Issuer.Value, [.. want.Audiences.Select(a => a.Value)])).ConfigureAwait(false);
            var principal = dialect.Principal(claims, token);
            activity?.SetTag(ZitadelAttributes.TokenKind, principal.Kind.ToString().ToLowerInvariant());
            return principal;
        }, (ZitadelAttributes.ServerAddress, Telemetry.Host(want.Issuer.Value))).ConfigureAwait(false);
    }

    /// <summary>An ID token or a logout token is not an access token.</summary>
    private static void RequireAccessToken(string token, string? want)
    {
        var claims = ZitadelJwt.Peek(token);
        string Name(string? value)
        {
            var lower = (value ?? "").ToLowerInvariant();
            return lower.StartsWith("application/", StringComparison.Ordinal) ? lower["application/".Length..] : lower;
        }
        string type;
        try
        {
            using var header = ZitadelJwt.Record(token.Split('.')[0]);
            type = Name(new ZitadelClaims(header.RootElement).String("typ"));
        }
        catch (Exception error) when (error is FormatException or JsonException or ArgumentException)
        {
            throw new ZitadelAuthException(ZitadelErrorCode.TokenInvalid);
        }
        var access = want is null
            ? type == "at+jwt" || (type is "jwt" or "" && !new[] { "nonce", "at_hash", "sid", "azp", "events" }.Any(n => claims.Get(n) is not null)
                && claims.String("jti") is not null)
            : type == Name(want);
        if (!access) throw new ZitadelAuthException(ZitadelErrorCode.TokenInvalid);
    }
}

/// <summary>Asks the issuer about a token (introspection, RFC 7662).</summary>
public sealed class ZitadelRemoteVerifier(ZitadelTokenClient client, IZitadelDialect? dialect = null, TimeSpan cacheFor = default) : IZitadelTokenVerifier
{
    private readonly IZitadelDialect _dialect = dialect ?? new ZitadelV4Dialect();

    public async Task<ZitadelPrincipal> VerifyAsync(ZitadelAccessToken token, ZitadelExpectation want, CancellationToken cancellationToken = default)
    {
        want.Check();
        if (want.TokenType is not null) throw new ZitadelAuthException(ZitadelErrorCode.TokenInvalid);
        var services = client.Services;
        var key = $"zitadel:introspection:{Crypto.Sha256(token.Reveal())}";
        ZitadelClaims? claims = null;
        if (cacheFor > TimeSpan.Zero)
        {
            try
            {
                if (await services.Cache.GetAsync(key, cancellationToken).ConfigureAwait(false) is { } stored)
                {
                    using var document = JsonDocument.Parse(stored);
                    claims = new ZitadelClaims(document.RootElement);
                }
            }
            catch (Exception error) when (error is not OperationCanceledException) { /* Ask the server. */ }
        }
        var fresh = claims is null;
        claims ??= await Telemetry.Observe(ZitadelAttributes.SpanTokenIntrospect, _ => client.IntrospectAsync(token, cancellationToken),
            (ZitadelAttributes.ServerAddress, Telemetry.Host(want.Issuer.Value))).ConfigureAwait(false);
        var now = services.Clock.Now().ToUnixTimeMilliseconds() / 1000.0;
        double? Number(string name) => claims.Get(name) is { ValueKind: JsonValueKind.Number } n ? n.GetDouble() : null;
        if (claims.Get("active")?.ValueKind != JsonValueKind.True
            || string.Equals(claims.String("token_type"), "refresh_token", StringComparison.OrdinalIgnoreCase))
            throw new ZitadelAuthException(ZitadelErrorCode.TokenInvalid);
        if (Number("exp") is not { } exp || Number("nbf") > now + 60) throw new ZitadelAuthException(ZitadelErrorCode.TokenInvalid);
        if (exp <= now) throw new ZitadelAuthException(ZitadelErrorCode.TokenExpired);
        if (claims.String("iss") != want.Issuer.Value) throw new ZitadelAuthException(ZitadelErrorCode.TokenInvalid);
        if (!want.Audiences.Any(a => claims.Strings("aud").Contains(a.Value))) throw new ZitadelAuthException(ZitadelErrorCode.TokenInvalid);
        var life = Math.Floor(Math.Min(cacheFor.TotalSeconds, exp - now));
        if (fresh && life >= 1)
        {
            try { await services.Cache.PutAsync(key, JsonSerializer.Serialize(claims.Json), TimeSpan.FromSeconds(life), cancellationToken).ConfigureAwait(false); }
            catch (Exception error) when (error is not OperationCanceledException) { /* Without the cache the server answers again. */ }
        }
        return _dialect.Principal(claims, token);
    }
}

/// <summary>A JWT is verified locally, any other token by introspection.</summary>
internal sealed class ZitadelTokenFormVerifier(IZitadelTokenVerifier local, IZitadelTokenVerifier remote) : IZitadelTokenVerifier
{
    public Task<ZitadelPrincipal> VerifyAsync(ZitadelAccessToken token, ZitadelExpectation want, CancellationToken cancellationToken = default) =>
        (ZitadelJwt.LooksLike(token.Reveal()) ? local : remote).VerifyAsync(token, want, cancellationToken);
}
