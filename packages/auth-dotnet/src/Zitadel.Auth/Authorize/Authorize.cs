using System.Globalization;

namespace Zitadel.Auth;

public sealed record ZitadelAuthorizeRequest(IReadOnlyList<KeyValuePair<string, string>> Params,
    string State = "", string Nonce = "", string Verifier = "")
{
    internal ZitadelAuthorizeRequest Set(params (string, string)[] values)
    {
        var list = Params.Where(p => !values.Any(v => v.Item1 == p.Key)).ToList();
        list.AddRange(values.Select(v => KeyValuePair.Create(v.Item1, v.Item2)));
        return this with { Params = list };
    }

    public override string ToString() => "ZitadelAuthorizeRequest";
}

public sealed record ZitadelAuthorizeAnswer(IReadOnlyList<KeyValuePair<string, string>> Params, string State, string Nonce,
    string Verifier, string Issuer, bool IssuerRequired)
{
    public override string ToString() => "ZitadelAuthorizeAnswer";
}

/// <summary>One part of the authorization request and the check of its answer.</summary>
public interface IZitadelAuthorizeStep
{
    ValueTask<ZitadelAuthorizeRequest> PrepareAsync(ZitadelAuthorizeRequest request, CancellationToken cancellationToken = default);
    ValueTask<ZitadelAuthorizeAnswer> AcceptAsync(ZitadelAuthorizeAnswer answer, CancellationToken cancellationToken = default);
}

internal static class Values
{
    public static string Random(IZitadelRandom? random)
    {
        var bytes = new byte[32];
        (random ?? SystemRandom.Instance).Fill(bytes);
        return Base64Url.Encode(bytes);
    }
}

public sealed class ZitadelStateStep(IZitadelRandom? random = null) : IZitadelAuthorizeStep
{
    public ValueTask<ZitadelAuthorizeRequest> PrepareAsync(ZitadelAuthorizeRequest request, CancellationToken cancellationToken = default)
    {
        var state = Values.Random(random);
        var nonce = Values.Random(random);
        return new((request with { State = state, Nonce = nonce }).Set(("state", state), ("nonce", nonce)));
    }

    public ValueTask<ZitadelAuthorizeAnswer> AcceptAsync(ZitadelAuthorizeAnswer answer, CancellationToken cancellationToken = default)
    {
        var got = string.Join(',', answer.Params.Where(p => p.Key == "state").Select(p => p.Value));
        return answer.State.Length > 0 && Crypto.Same(got, answer.State)
            ? new(answer) : throw new ZitadelAuthException(ZitadelErrorCode.CallbackInvalid);
    }
}

public sealed class ZitadelPkceStep(IZitadelRandom? random = null) : IZitadelAuthorizeStep
{
    public static string Challenge(string verifier) => Crypto.Sha256(verifier);

    public ValueTask<ZitadelAuthorizeRequest> PrepareAsync(ZitadelAuthorizeRequest request, CancellationToken cancellationToken = default)
    {
        var verifier = Values.Random(random);
        return new((request with { Verifier = verifier }).Set(("code_challenge", Challenge(verifier)), ("code_challenge_method", "S256")));
    }

    public ValueTask<ZitadelAuthorizeAnswer> AcceptAsync(ZitadelAuthorizeAnswer answer, CancellationToken cancellationToken = default) =>
        answer.Verifier.Length > 0 ? new(answer) : throw new ZitadelAuthException(ZitadelErrorCode.CallbackInvalid);
}

public sealed class ZitadelIssuerStep : IZitadelAuthorizeStep
{
    public ValueTask<ZitadelAuthorizeRequest> PrepareAsync(ZitadelAuthorizeRequest request, CancellationToken cancellationToken = default) => new(request);

    public ValueTask<ZitadelAuthorizeAnswer> AcceptAsync(ZitadelAuthorizeAnswer answer, CancellationToken cancellationToken = default)
    {
        var found = answer.Params.Where(p => p.Key == "iss").Select(p => p.Value).FirstOrDefault();
        var refused = found is null ? answer.IssuerRequired : found != answer.Issuer;
        return refused ? throw new ZitadelAuthException(ZitadelErrorCode.IssuerMismatch) : new(answer);
    }
}

public sealed class ZitadelResourceStep(IReadOnlyList<ZitadelResourceUrl> resources) : IZitadelAuthorizeStep
{
    public ValueTask<ZitadelAuthorizeRequest> PrepareAsync(ZitadelAuthorizeRequest request, CancellationToken cancellationToken = default) =>
        new(request with { Params = [.. request.Params, .. resources.Select(r => KeyValuePair.Create("resource", r.Value))] });

    public ValueTask<ZitadelAuthorizeAnswer> AcceptAsync(ZitadelAuthorizeAnswer answer, CancellationToken cancellationToken = default) => new(answer);
}

/// <summary>How strong and how fresh a login must be.</summary>
public sealed record ZitadelAssurance(bool Mfa = false, int? MaxAgeSeconds = null, IReadOnlyList<string>? Acr = null)
{
    internal void Check()
    {
        if (MaxAgeSeconds is <= 0) throw ZitadelAuthException.Config("maxAgeSeconds");
    }

    internal bool Met(string? acr, IReadOnlyList<string> amr, DateTimeOffset? authTime, DateTimeOffset now, TimeSpan leeway,
        IReadOnlyList<string> mfaAcrValues)
    {
        if (Mfa && !amr.Contains("mfa") && (acr is null || !mfaAcrValues.Contains(acr))) return false;
        if (Acr is { Count: > 0 } && (acr is null || !Acr.Contains(acr))) return false;
        return MaxAgeSeconds is not { } max || (authTime is { } at && now - at <= TimeSpan.FromSeconds(max) + leeway);
    }
}

public sealed class ZitadelAssuranceStep : IZitadelAuthorizeStep
{
    private readonly ZitadelAssurance _assurance;
    private readonly IReadOnlyList<string> _mfaAcrValues;

    public ZitadelAssuranceStep(ZitadelAssurance assurance, IReadOnlyList<string>? mfaAcrValues = null)
    {
        assurance.Check();
        _assurance = assurance;
        _mfaAcrValues = mfaAcrValues ?? ["mfa"];
    }

    public ValueTask<ZitadelAuthorizeRequest> PrepareAsync(ZitadelAuthorizeRequest request, CancellationToken cancellationToken = default)
    {
        var values = _assurance.Acr is { Count: > 0 } acr ? acr : _assurance.Mfa ? _mfaAcrValues : [];
        if (_assurance.MaxAgeSeconds is { } max) request = request.Set(("max_age", max.ToString(CultureInfo.InvariantCulture)));
        if (values.Count > 0) request = request.Set(("acr_values", string.Join(' ', values)));
        return new(request);
    }

    public ValueTask<ZitadelAuthorizeAnswer> AcceptAsync(ZitadelAuthorizeAnswer answer, CancellationToken cancellationToken = default) => new(answer);
}
