using System.Security.Cryptography;
using System.Text;
using System.Net;
using System.Text.Json;

namespace Zitadel.Auth;

public sealed record ZitadelLogoutStartOptions(string? ReturnTo = null, bool RevokeTokens = false);

/// <summary>Accepts a logout notice of the server.</summary>
public interface IZitadelLogoutReceiver
{
    Task<HttpResponseMessage> ReceiveAsync(HttpRequestMessage request, CancellationToken cancellationToken = default);
}

public sealed record ZitadelLogoutTarget(ZitadelUserId? UserId, ZitadelServerSessionId? ServerSessionId);

internal sealed record LogoutParts
{
    public required ZitadelAuthConfig Config { get; init; }
    public required ZitadelServices Services { get; init; }
    public required Func<CancellationToken, Task<ZitadelServerMetadata>> Metadata { get; init; }
    public required Func<CancellationToken, Task<ZitadelKeySet>> Keys { get; init; }
    public IReadOnlyList<IZitadelAlgorithm>? Algorithms { get; init; }
    public required ZitadelSessions Sessions { get; init; }
    public ZitadelSealer? Sealer { get; init; }
    public required ZitadelTokenClient TokenClient { get; init; }
    public IZitadelSessionIndex? Index { get; init; }
    public Action<Exception>? Warn { get; init; }
}

internal sealed class BackChannelReceiver(LogoutParts parts, IZitadelSessionIndex index) : IZitadelLogoutReceiver
{
    private const string Event = "http://schemas.openid.net/event/backchannel-logout";

    public Task<HttpResponseMessage> ReceiveAsync(HttpRequestMessage request, CancellationToken cancellationToken = default) =>
        Telemetry.Observe(ZitadelAttributes.SpanLogoutReceive, async _ =>
        {
            static HttpResponseMessage Answer(HttpStatusCode status)
            {
                var response = new HttpResponseMessage(status);
                response.Headers.TryAddWithoutValidation("cache-control", "no-store");
                return response;
            }
            if (request.Method != HttpMethod.Post) return Answer(HttpStatusCode.MethodNotAllowed);
            try
            {
                var (target, mark, life) = await ReadAsync(request, cancellationToken).ConfigureAwait(false);
                if (target.ServerSessionId is { } session) await index.DeleteByServerSessionAsync(session, cancellationToken).ConfigureAwait(false);
                else if (target.UserId is { } user) await index.DeleteByUserAsync(user, cancellationToken).ConfigureAwait(false);
                // Marked after the delete, so that a failed delete can be sent again. Of two
                // equal messages at the same moment only one is accepted.
                if (!await parts.Services.Cache.AddIfAbsentAsync(mark, life, cancellationToken).ConfigureAwait(false))
                    throw new ZitadelAuthException(ZitadelErrorCode.ProofRepeated);
                return Answer(HttpStatusCode.OK);
            }
            catch (Exception error) when (!cancellationToken.IsCancellationRequested)
            {
                var retry = error is not ZitadelAuthException known || known.Temporary;
                return Answer(retry ? HttpStatusCode.ServiceUnavailable : HttpStatusCode.BadRequest);
            }
        }, (ZitadelAttributes.LogoutKind, "back_channel"));

    private async Task<(ZitadelLogoutTarget, string, TimeSpan)> ReadAsync(HttpRequestMessage request, CancellationToken cancellationToken)
    {
        static ZitadelAuthException Invalid() => new(ZitadelErrorCode.TokenInvalid);
        var services = parts.Services;
        var token = Query.Parse(await Forms.ReadAsync(request, 1 << 20, cancellationToken).ConfigureAwait(false) ?? throw Invalid()).Get("logout_token");
        if (string.IsNullOrEmpty(token)) throw Invalid();
        var metadata = await parts.Metadata(cancellationToken).ConfigureAwait(false);
        var keys = await parts.Keys(cancellationToken).ConfigureAwait(false);
        var claims = await new ZitadelJwt(parts.Algorithms, services.Clock, parts.Config.Leeway).VerifyAsync(token, keys.KeysAsync,
            new ZitadelJwtExpectation(metadata.Issuer, [parts.Config.RequiredClientId()])).ConfigureAwait(false);
        var sub = claims.String("sub");
        var sid = claims.String("sid");
        var jti = claims.String("jti");
        // The type is optional. ZITADEL v4 sends JWT, the standard says logout+jwt.
        using var header = ZitadelJwt.Record(token.Split('.')[0]);
        var typed = !header.RootElement.TryGetProperty("typ", out var typ)
            || (typ.ValueKind == JsonValueKind.String
                && typ.GetString()!.ToLowerInvariant() is "logout+jwt" or "jwt" or "application/logout+jwt" or "application/jwt");
        if (!typed || claims.Get("events") is not { ValueKind: JsonValueKind.Object } events
            || !events.TryGetProperty(Event, out var happened) || happened.ValueKind != JsonValueKind.Object
            || claims.Get("nonce") is not null || claims.Get("iat")?.ValueKind != JsonValueKind.Number || jti is null
            || (sub is null && sid is null)) throw Invalid();
        var mark = $"zitadel:replay:logout:{Crypto.Sha256(string.Join('\n', metadata.Issuer, jti))}";
        var exp = claims.Get("exp") is { ValueKind: JsonValueKind.Number } e ? e.GetDouble() : 0;
        var left = exp - (services.Clock.Now().ToUnixTimeMilliseconds() / 1000.0) + (parts.Config.Leeway?.TotalSeconds ?? 0);
        if (await services.Cache.GetAsync(mark, cancellationToken).ConfigureAwait(false) is not null)
            throw new ZitadelAuthException(ZitadelErrorCode.ProofRepeated);
        var target = new ZitadelLogoutTarget(sub is null ? null : ZitadelUserId.From(sub), sid is null ? null : ZitadelServerSessionId.From(sid));
        return (target, mark, TimeSpan.FromSeconds(Math.Max(Math.Ceiling(left), 1)));
    }
}

internal static class Forms
{
    /// <summary>The body as text, or null when it is over the limit.</summary>
    public static async Task<string?> ReadAsync(HttpRequestMessage request, int limit, CancellationToken cancellationToken)
    {
        if (request.Content is null) return "";
        try { await request.Content.LoadIntoBufferAsync(limit, cancellationToken).ConfigureAwait(false); }
        catch (HttpRequestException) { return null; }
        var bytes = await request.Content.ReadAsByteArrayAsync(cancellationToken).ConfigureAwait(false);
        return bytes.Length > limit ? null : System.Text.Encoding.UTF8.GetString(bytes);
    }
}

/// <summary>Ends the session here and, with a redirect login, at the server.</summary>
public sealed class ZitadelLogout
{
    private readonly LogoutParts _parts;
    internal ZitadelLogout(LogoutParts parts) => _parts = parts;

    private static string LocalReturn(string? value, string redirectUrl, string fallback)
    {
        var path = ZitadelReturnTo.Resolve(value, redirectUrl, fallback);
        var local = path.StartsWith('/') && !path.StartsWith("//", StringComparison.Ordinal) && !path.StartsWith("/\\", StringComparison.Ordinal);
        return local ? path : fallback;
    }

    private static ZitadelRedirect To(string location, IReadOnlyList<string> cookies) => new(new Uri(location, UriKind.RelativeOrAbsolute), cookies);

    public Task<ZitadelRedirect> StartAsync(HttpRequestMessage request, ZitadelLogoutStartOptions? logout = null, CancellationToken cancellationToken = default)
    {
        logout ??= new();
        return Telemetry.Observe(ZitadelAttributes.SpanLogoutStart, _ => RunAsync(request, logout, cancellationToken),
            (ZitadelAttributes.LogoutRevoke, logout.RevokeTokens), (ZitadelAttributes.ServerAddress, Telemetry.Host(_parts.Config.Issuer)));
    }

    private async Task<ZitadelRedirect> RunAsync(HttpRequestMessage request, ZitadelLogoutStartOptions logout, CancellationToken cancellationToken)
    {
        var (config, sessions) = (_parts.Config, _parts.Sessions);
        if (sessions.Hosted is { } hosted)
        {
            var origin = config.RedirectUrl ?? hosted.Origin(request).AbsoluteUri;
            var location = LocalReturn(logout.ReturnTo, origin, config.DefaultReturnTo ?? "/");
            return To(location, await hosted.SignOutAsync(request, cancellationToken).ConfigureAwait(false));
        }
        var redirectUrl = RedirectUrl();
        var returnTo = LocalReturn(logout.ReturnTo, redirectUrl, config.DefaultReturnTo ?? "/");
        ZitadelUserSession? session;
        try { session = await sessions.LoadAsync(request, cancellationToken).ConfigureAwait(false); }
        catch (ZitadelAuthException error) when (error.Code == ZitadelErrorCode.RenewalRefused) { session = null; }
        if (session is null) return To(returnTo, []);
        if (logout.RevokeTokens)
        {
            foreach (var set in new[] { session.Tokens }.Concat(session.ResourceTokens.Values))
            {
                if (set.RefreshToken is { } refresh) await Revoke(ZitadelSecret.From(refresh.Reveal())).ConfigureAwait(false);
                await Revoke(ZitadelSecret.From(set.AccessToken.Reveal())).ConfigureAwait(false);
            }
        }
        var cookies = (await sessions.EndAsync(session, cancellationToken).ConfigureAwait(false)).ToList();
        ZitadelServerMetadata? metadata = null;
        try { metadata = await _parts.Metadata(cancellationToken).ConfigureAwait(false); }
        catch (ZitadelAuthException error) { _parts.Warn?.Invoke(error); }
        if (metadata?.EndSessionEndpoint is not { } endpoint || session.Tokens.IdToken is not { } idToken) return To(returnTo, cookies);
        var secure = redirectUrl.StartsWith("https:", StringComparison.Ordinal);
        var state = Values.Random(_parts.Services.Random);
        cookies.Add(Cookies.Set(Cookies.Name("zitadel-logout", secure), Sealer().Seal("logout", $"{state}\n{returnTo}"), 600, secure));
        var values = new List<KeyValuePair<string, string>>
        {
            new("client_id", config.RequiredClientId()),
            new("id_token_hint", idToken.Reveal()),
            new("post_logout_redirect_uri", new Uri(new Uri(redirectUrl), "logout/callback").AbsoluteUri),
            new("state", state),
        };
        return To(Query.Append(endpoint, values), cookies);

        async Task Revoke(ZitadelSecret token)
        {
            try { await _parts.TokenClient.RevokeAsync(token, cancellationToken).ConfigureAwait(false); }
            catch (ZitadelAuthException error) { _parts.Warn?.Invoke(error); }
        }
    }

    public Task<ZitadelRedirect> FinishAsync(HttpRequestMessage request, CancellationToken cancellationToken = default)
    {
        cancellationToken.ThrowIfCancellationRequested();
        var redirectUrl = RedirectUrl();
        var secure = redirectUrl.StartsWith("https:", StringComparison.Ordinal);
        var name = Cookies.Name("zitadel-logout", secure);
        var stored = Cookies.Read(request).GetValueOrDefault(name);
        var parts = (stored is null ? null : Sealer().Open("logout", stored))?.Split('\n');
        var state = parts?[0];
        if (string.IsNullOrEmpty(state) || !Same(state, Query.Parse(request.RequestUri!.Query).Get("state")))
            throw new ZitadelAuthException(ZitadelErrorCode.CallbackInvalid);
        var returnTo = parts!.Length > 1 ? parts[1] : "";
        return Task.FromResult(To(LocalReturn(returnTo, redirectUrl, _parts.Config.DefaultReturnTo ?? "/"), [Cookies.Set(name, "", 0, secure)]));
    }

    // The time does not show how much of a guessed state is right.
    private static bool Same(string expected, string? found) => found is not null
        && CryptographicOperations.FixedTimeEquals(Encoding.UTF8.GetBytes(expected), Encoding.UTF8.GetBytes(found));

    public IZitadelLogoutReceiver BackChannel() =>
        new BackChannelReceiver(_parts, _parts.Index ?? throw ZitadelAuthException.Config("sessionSource"));

    private ZitadelSealer Sealer() => _parts.Sealer ?? throw ZitadelAuthException.Config("secrets");
    private string RedirectUrl() => _parts.Config.RedirectUrl ?? throw ZitadelAuthException.Config("redirectUrl");
}
