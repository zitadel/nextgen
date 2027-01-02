using System.Globalization;
using System.Security.Cryptography;
using System.Text;
using System.Text.Json;
using System.Text.Json.Nodes;

namespace Zitadel.Auth;

/// <summary>A refused DPoP proof, with the headers of the answer (a new nonce).</summary>
internal static class Dpop
{
    public const string Headers = "zitadel.headers";

    public static ZitadelAuthException Refused(string name, string code = ZitadelErrorCode.ProofInvalid) =>
        new(code, standard: "RFC 9449", serverError: name);

    public static string Canonical(Uri url)
    {
        static string Segment(string value)
        {
            var result = new StringBuilder();
            for (var at = 0; at < value.Length; at++)
            {
                var c = value[at];
                if (c == '%')
                {
                    if (at + 2 >= value.Length || !char.IsAsciiHexDigit(value[at + 1]) || !char.IsAsciiHexDigit(value[at + 2])) return value;
                    c = (char)Convert.ToByte(value.Substring(at + 1, 2), 16);
                    at += 2;
                }
                if (char.IsAsciiLetterOrDigit(c) || "-_.~$&+=:@".Contains(c)) result.Append(c);
                else result.Append(CultureInfo.InvariantCulture, $"%{(int)c:X2}");
            }
            return result.ToString();
        }
        var host = url.HostNameType == UriHostNameType.Dns ? url.IdnHost : url.Host;
        var port = url.IsDefaultPort ? "" : string.Create(CultureInfo.InvariantCulture, $":{url.Port}");
        return $"{url.Scheme}://{host.ToLowerInvariant()}{port}{string.Join('/', url.AbsolutePath.Split('/').Select(Segment))}";
    }

    public static JsonObject? PublicJwk(JsonNode? value)
    {
        if (value is not JsonObject members) return null;
        string[]? names = Jwk.Text(members, "kty") switch
        {
            "RSA" => ["kty", "n", "e"],
            "EC" => ["kty", "crv", "x", "y"],
            "OKP" => ["kty", "crv", "x"],
            _ => null,
        };
        if (names is null || new[] { "d", "p", "q", "dp", "dq", "qi", "oth", "k" }.Any(members.ContainsKey)
            || names.Any(n => Jwk.Text(members, n) is null)) return null;
        var jwk = new JsonObject();
        foreach (var name in names) jwk[name] = Jwk.Text(members, name);
        return Jwk.Usable(jwk) ? jwk : null;
    }
}

/// <summary>Sends DPoP proofs (RFC 9449) with an ES256 or Ed25519 key.</summary>
public sealed class ZitadelDPoPSender : IZitadelProofSender
{
    private readonly IZitadelSigner _signer;
    private readonly IZitadelClock _clock;
    private readonly JsonObject _jwk;

    public ZitadelDPoPSender(IZitadelSigner signer, IZitadelClock? clock = null)
    {
        _signer = signer ?? throw ZitadelAuthException.Config("dpop");
        _clock = clock ?? SystemClock.Instance;
        var key = signer.PublicKey();
        var jwk = (JsonObject)key.Jwk.DeepClone();
        foreach (var name in new[] { "alg", "key_ops", "ext", "use", "kid" }) jwk.Remove(name);
        var clean = Dpop.PublicJwk(jwk);
        var want = key.Algorithm switch { "ES256" => ("EC", "P-256"), "EdDSA" => ("OKP", "Ed25519"), _ => ("", "") };
        if (clean is null || Jwk.Text(clean, "kty") != want.Item1 || Jwk.Text(clean, "crv") != want.Item2) throw ZitadelAuthException.Config("dpop");
        _jwk = clean;
        Algorithm = key.Algorithm;
        Thumbprint = ZitadelThumbprint.Of(new ZitadelPublicKey(clean, key.Algorithm));
    }

    public string Algorithm { get; }
    public string Thumbprint { get; }

    internal async Task<string> ProofAsync(string method, string url, ZitadelAccessToken? token, string? nonce, CancellationToken cancellationToken)
    {
        var claims = new JsonObject
        {
            ["htm"] = method,
            ["htu"] = Dpop.Canonical(new Uri(url)),
            ["iat"] = _clock.Now().ToUnixTimeSeconds(),
            ["jti"] = Base64Url.Encode(RandomNumberGenerator.GetBytes(16)),
        };
        if (!string.IsNullOrEmpty(nonce)) claims["nonce"] = nonce;
        if (token is not null) claims["ath"] = Crypto.Sha256(token.Reveal());
        return await new ZitadelJwt(clock: _clock).SignAsync(claims, _signer,
            new JsonObject { ["typ"] = "dpop+jwt", ["jwk"] = _jwk.DeepClone() }, cancellationToken).ConfigureAwait(false);
    }

    /// <summary>
    /// Sets the <c>DPoP</c> header, and with a token also the <c>Authorization</c> header of the DPoP scheme.
    /// Token, introspection and revocation requests pass no token.
    /// </summary>
    public async Task ProveAsync(HttpRequestMessage request, ZitadelAccessToken? token, string? nonce, CancellationToken cancellationToken = default)
    {
        var proof = await ProofAsync(request.Method.Method, request.RequestUri!.AbsoluteUri, token, nonce, cancellationToken).ConfigureAwait(false);
        Messages.SetHeader(request, "dpop", proof);
        if (token is not null) Messages.SetHeader(request, "authorization", $"DPoP {token.Reveal()}");
    }
}

/// <summary>Checks DPoP proofs. The request must carry the public address of the API.</summary>
public sealed class ZitadelDPoPChecker : IZitadelProofChecker
{
    private const string NoncePurpose = "dpop-nonce";
    private readonly ZitadelReplayGuard _replay;
    private readonly IReadOnlyList<IZitadelAlgorithm> _algorithms;
    private readonly IZitadelClock _clock;
    private readonly double _window;
    private readonly ZitadelSealer? _nonce;

    public ZitadelDPoPChecker(ZitadelReplayGuard replay, IReadOnlyList<IZitadelAlgorithm>? algorithms = null, TimeSpan? window = null,
        ZitadelSealer? nonce = null, bool allowBearer = false, IZitadelClock? clock = null, int maxProofsPerUser = 5000)
    {
        if (maxProofsPerUser < 1) throw ZitadelAuthException.Config("maxProofsPerUser");
        MaxProofsPerUser = maxProofsPerUser;
        _replay = replay ?? throw ZitadelAuthException.Config("replayGuard");
        var span = window ?? TimeSpan.FromMinutes(5);
        if (span <= TimeSpan.Zero || span > TimeSpan.FromMinutes(5)) throw ZitadelAuthException.Config("window");
        _algorithms = [.. algorithms ?? ZitadelStandardAlgorithms.All];
        Algorithms = [.. _algorithms.Select(a => a.Name)];
        if (Algorithms.Count == 0 || Algorithms.Any(name => name is "" or "none" || name.StartsWith("HS", StringComparison.Ordinal)))
            throw ZitadelAuthException.Config("algorithms");
        _window = span.TotalSeconds;
        _nonce = nonce;
        _clock = clock ?? SystemClock.Instance;
        AllowBearer = allowBearer;
    }

    public bool BindsKey => true;
    public IReadOnlyList<string> Algorithms { get; }
    public bool AllowBearer { get; }

    /// <summary>
    /// The most unexpired proofs that one user and client can hold, by the <c>iss</c>, <c>sub</c> and <c>client_id</c> of the token.
    /// A token without <c>sub</c> counts against its key.
    /// </summary>
    public int MaxProofsPerUser { get; }

    public async Task<IReadOnlyDictionary<string, string>> CheckAsync(HttpRequestMessage request, ZitadelClaims claims,
        CancellationToken cancellationToken = default)
    {
        var proof = Messages.Header(request, "dpop");
        var authorization = Messages.Header(request, "authorization");
        if (proof is null || proof.Length > 4096 || proof.Contains(',') || authorization is null || authorization.Contains(','))
            throw Dpop.Refused("invalid_dpop_proof");
        var space = authorization.IndexOf(' ');
        var token = space < 0 ? "" : authorization[(space + 1)..].Trim();
        if (space < 0 || !authorization[..space].Equals("dpop", StringComparison.OrdinalIgnoreCase) || token.Length == 0)
            throw Dpop.Refused("invalid_token");
        var (payload, key) = Open(proof) ?? throw Dpop.Refused("invalid_dpop_proof");
        var url = request.RequestUri!;
        if (payload.String("htm") != request.Method.Method
            || !Uri.TryCreate(payload.String("htu"), UriKind.Absolute, out var target) || target.UserInfo.Length > 0
            || Dpop.Canonical(target) != Dpop.Canonical(url)) throw Dpop.Refused("invalid_dpop_proof");
        var now = _clock.Now().ToUnixTimeMilliseconds() / 1000.0;
        var jti = payload.String("jti");
        if (payload.Get("iat") is not { ValueKind: JsonValueKind.Number } issued || !(Math.Abs(now - issued.GetDouble()) <= _window)
            || string.IsNullOrEmpty(jti) || payload.String("ath") != Crypto.Sha256(token)) throw Dpop.Refused("invalid_dpop_proof");
        var thumbprint = ZitadelThumbprint.Of(key);
        if (claims.Get("cnf") is not { } cnf || Binding.Thumbprint(cnf, "jkt") != thumbprint) throw Dpop.Refused("invalid_token");
        var headers = CheckNonce(payload.String("nonce"), now);
        // The replay guard comes last, so that a refused proof is not used up.
        var first = await _replay.FirstAsync("dpop", $"{thumbprint}.{jti}",
            TimeSpan.FromSeconds(Math.Ceiling(issued.GetDouble() - now + _window + 1)),
            new ZitadelQuota(ProofOwner(claims, thumbprint), MaxProofsPerUser), cancellationToken).ConfigureAwait(false);
        return first ? headers : throw Dpop.Refused("invalid_dpop_proof", ZitadelErrorCode.ProofRepeated);
    }

    /// <summary>A token without sub counts against its key, so that such tokens do not share one limit.</summary>
    private static string ProofOwner(ZitadelClaims claims, string thumbprint)
    {
        var (kind, user) = claims.String("sub") is { Length: > 0 } sub ? ("sub", sub) : ("jkt", thumbprint);
        var issuer = claims.String("iss") is { } iss ? Quoted(iss) : "null";
        var client = claims.String("client_id") is { } id ? Quoted(id) : "null";
        return $"[\"{kind}\",{issuer},{Quoted(user)},{client}]";
    }

    /// <summary>The JSON string that all Zitadel auth libraries write alike, as JSON.stringify does. The .NET serializer escapes more.</summary>
    private static string Quoted(string value)
    {
        var result = new StringBuilder("\"");
        for (var at = 0; at < value.Length; at++)
        {
            var c = value[at];
            if (char.IsHighSurrogate(c) && at + 1 < value.Length && char.IsLowSurrogate(value[at + 1]))
            {
                result.Append(c).Append(value[++at]);
                continue;
            }
            _ = c switch
            {
                '"' => result.Append("\\\""),
                '\\' => result.Append("\\\\"),
                '\b' => result.Append("\\b"),
                '\f' => result.Append("\\f"),
                '\n' => result.Append("\\n"),
                '\r' => result.Append("\\r"),
                '\t' => result.Append("\\t"),
                _ when c < ' ' || char.IsSurrogate(c) => result.Append(CultureInfo.InvariantCulture, $"\\u{(int)c:x4}"),
                _ => result.Append(c),
            };
        }
        return result.Append('"').ToString();
    }

    private (ZitadelClaims, ZitadelPublicKey)? Open(string proof)
    {
        try
        {
            var parts = proof.Split('.');
            if (parts.Length != 3) return null;
            var header = JsonNode.Parse(new UTF8Encoding(false, true).GetString(Base64Url.Decode(parts[0]))) as JsonObject;
            if (header is null || Jwk.Text(header, "typ") != "dpop+jwt" || header.ContainsKey("crit")) return null;
            var jwk = Dpop.PublicJwk(header["jwk"]);
            var algorithm = _algorithms.FirstOrDefault(a => a.Name == Jwk.Text(header, "alg"));
            if (jwk is null || algorithm is null) return null;
            var key = new ZitadelPublicKey(jwk, algorithm.Name);
            if (!algorithm.Verify(key, Encoding.ASCII.GetBytes($"{parts[0]}.{parts[1]}"), Base64Url.Decode(parts[2]))) return null;
            using var body = ZitadelJwt.Record(parts[1]);
            return (new ZitadelClaims(body.RootElement), key);
        }
        catch (Exception error) when (error is FormatException or JsonException or ArgumentException or InvalidOperationException)
        {
            return null;
        }
    }

    private Dictionary<string, string> CheckNonce(string? nonce, double now)
    {
        var headers = new Dictionary<string, string>(StringComparer.OrdinalIgnoreCase);
        if (_nonce is null) return headers;
        var plain = nonce is null ? null : _nonce.Open(NoncePurpose, nonce);
        double? age = plain is { Length: > 0 } && plain.All(char.IsAsciiDigit) ? now - double.Parse(plain, CultureInfo.InvariantCulture) : null;
        var valid = age is { } a && Math.Abs(a) <= _window;
        if (valid && age <= _window / 2) return headers;
        headers["dpop-nonce"] = _nonce.Seal(NoncePurpose, ((long)Math.Floor(now)).ToString(CultureInfo.InvariantCulture));
        if (valid) return headers;
        var error = Dpop.Refused("use_dpop_nonce");
        error.Data[Dpop.Headers] = headers;
        throw error;
    }
}

internal sealed record SentToken(string Scheme, string? Token = null, bool Invalid = false);

internal sealed record BindingRefusal(int Status, string Name, string Code, Exception? Cause);

/// <summary>How a guard and an MCP gate read the token and check what it is bound to.</summary>
internal static class Binding
{
    public static string? Thumbprint(JsonElement cnf, string name) =>
        cnf.ValueKind == JsonValueKind.Object && cnf.TryGetProperty(name, out var value) && value.ValueKind == JsonValueKind.String
        && value.GetString() is { Length: > 0 } text ? text : null;

    private static string SchemeOf(string value) => value.Trim().Split(' ')[0].ToLowerInvariant() switch
    {
        "bearer" => "Bearer",
        "dpop" => "DPoP",
        _ => "",
    };

    public static SentToken ReadToken(HttpRequestMessage request)
    {
        var query = request.RequestUri?.Query.TrimStart('?') ?? "";
        if (query.Split('&').Any(p => Uri.UnescapeDataString(p.Split('=')[0].Replace('+', ' ')) == "access_token"))
            return new("Bearer", Invalid: true);
        var header = Messages.Header(request, "authorization");
        if (header is null) return new("");
        var scheme = SchemeOf(header);
        if (scheme.Length == 0)
            return header.Split(',').Skip(1).Any(p => SchemeOf(p).Length > 0) ? new("Bearer", Invalid: true) : new("");
        var space = header.IndexOf(' ');
        var token = space < 0 ? "" : header[(space + 1)..].Trim();
        return token.Length == 0 || token.Contains(' ') || token.Contains(',') ? new(scheme, Invalid: true) : new(scheme, token);
    }

    public static ZitadelDPoPChecker? SchemeChecker(IReadOnlyList<IZitadelProofChecker> checkers) => checkers.OfType<ZitadelDPoPChecker>().FirstOrDefault();

    public static bool AllowsBearer(IReadOnlyList<IZitadelProofChecker> checkers) => !checkers.OfType<ZitadelDPoPChecker>().Any(c => !c.AllowBearer);

    /// <summary>The request with the public address of the API in place of the Host header.</summary>
    private static async Task<HttpRequestMessage> PublicAsync(HttpRequestMessage request, string? address, bool body,
        CancellationToken cancellationToken)
    {
        var url = request.RequestUri!;
        var origin = (address is null ? url : new Uri(address)).GetLeftPart(UriPartial.Authority);
        var copy = new HttpRequestMessage(request.Method, origin + url.PathAndQuery);
        foreach (var header in request.Headers.NonValidated) copy.Headers.TryAddWithoutValidation(header.Key, header.Value);
        if (body && request.Content is not null)
        {
            if (await Messages.BodyAsync(request, cancellationToken).ConfigureAwait(false) is { } data)
            {
                copy.Content = new ByteArrayContent(data);
                foreach (var header in request.Content.Headers.NonValidated) copy.Content.Headers.TryAddWithoutValidation(header.Key, header.Value);
            }
        }
        return copy;
    }

    public static async Task<(Dictionary<string, string> Headers, BindingRefusal? Refusal)> CheckAsync(HttpRequestMessage request,
        string? address, string scheme, ZitadelClaims claims, IReadOnlyList<IZitadelProofChecker> checkers, CancellationToken cancellationToken)
    {
        var headers = new Dictionary<string, string>(StringComparer.OrdinalIgnoreCase);
        var hasScheme = SchemeChecker(checkers) is not null;
        var cnf = claims.Get("cnf");
        var refused = scheme == "DPoP"
            ? !hasScheme || cnf is null || Thumbprint(cnf.Value, "jkt") is null
            // A token that is bound to a key is worthless without a check of that key.
            : (cnf is not null && (hasScheme || !checkers.Any(c => c.BindsKey))) || (hasScheme && !AllowsBearer(checkers));
        if (refused) return (headers, new(401, "invalid_token", ZitadelErrorCode.ProofInvalid, null));
        void Collect(IReadOnlyDictionary<string, string>? added)
        {
            foreach (var (name, value) in added ?? new Dictionary<string, string>()) headers[name] = value;
        }
        foreach (var checker in checkers)
        {
            if (checker is ZitadelDPoPChecker && scheme != "DPoP") continue;
            try
            {
                var seen = await PublicAsync(request, address, checker is not ZitadelDPoPChecker, cancellationToken).ConfigureAwait(false);
                Collect(await checker.CheckAsync(seen, claims, cancellationToken).ConfigureAwait(false));
            }
            catch (Exception cause)
            {
                cancellationToken.ThrowIfCancellationRequested();
                Collect(cause.Data[Dpop.Headers] as IReadOnlyDictionary<string, string>);
                var known = cause as ZitadelAuthException;
                var code = known?.Code ?? ZitadelErrorCode.ProofInvalid;
                var status = code switch
                {
                    ZitadelErrorCode.ProofLimitReached => 429,
                    ZitadelErrorCode.StoreUnavailable or ZitadelErrorCode.ServerUnavailable => 503,
                    _ => 401,
                };
                return (headers, new(status, (scheme == "DPoP" ? known?.ServerError : null) ?? "invalid_token", code, cause));
            }
        }
        return (headers, null);
    }

    public static IReadOnlyList<ZitadelChallenge> Challenges(ZitadelChallenge fields, string scheme, IReadOnlyList<IZitadelProofChecker> checkers)
    {
        var found = SchemeChecker(checkers);
        if (found is null) return [fields with { Scheme = "Bearer" }];
        var clean = fields with { Error = null, ErrorDescription = null };
        ZitadelChallenge DpopOf(ZitadelChallenge of) => of with { Scheme = "DPoP", Algs = found.Algorithms };
        if (!AllowsBearer(checkers)) return [DpopOf(fields)];
        return scheme == "DPoP" ? [DpopOf(fields), clean with { Scheme = "Bearer" }] : [fields with { Scheme = "Bearer" }, DpopOf(clean)];
    }
}
