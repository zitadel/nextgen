using System.Text;
using System.Text.Json;
using System.Text.Json.Nodes;

namespace Zitadel.Auth;

public sealed record ZitadelEntity(string Type, string Id);

public sealed record ZitadelEvaluation(ZitadelEntity Subject, string Action, ZitadelEntity Resource, JsonObject Context);

public interface IZitadelCoazEvaluator
{
    Task<IReadOnlyList<ZitadelAnswer>> EvaluateAsync(IReadOnlyList<ZitadelEvaluation> questions, CancellationToken cancellationToken = default);
}

public enum ZitadelIdEncoding
{
    None,
    OpenFga,
}

/// <summary>Asks an AuthZEN 1.0 policy decision point, for example OpenFGA.</summary>
public sealed class ZitadelAuthZenDecider : IZitadelDecider, IZitadelCoazEvaluator
{
    private sealed record Endpoints(string One, string? All);

    private readonly string _issuer;
    private readonly ZitadelServices _services;
    private readonly Func<IZitadelTokenSource?> _tokens;
    private readonly string? _endpoint;
    private readonly int _max;
    private readonly ZitadelIdEncoding _encoding;
    private readonly TimeSpan _timeout;
    private Endpoints? _endpoints;

    public ZitadelAuthZenDecider(ZitadelAuth auth, string? endpoint = null, IZitadelTokenSource? tokenSource = null,
        int maxEvaluations = 20, ZitadelIdEncoding idEncoding = ZitadelIdEncoding.None, TimeSpan? timeout = null)
        : this(auth.Issuer, auth.Services, () => tokenSource ?? auth.ServiceTokenSource(), endpoint, maxEvaluations, idEncoding, timeout) { }

    /// <summary>For a decision point beside an application that has no <see cref="ZitadelAuth"/>.</summary>
    public ZitadelAuthZenDecider(string issuer, ZitadelServices services, IZitadelTokenSource? tokenSource = null, string? endpoint = null,
        int maxEvaluations = 20, ZitadelIdEncoding idEncoding = ZitadelIdEncoding.None, TimeSpan? timeout = null)
        : this(issuer, services, () => tokenSource, endpoint, maxEvaluations, idEncoding, timeout) { }

    private ZitadelAuthZenDecider(string issuer, ZitadelServices services, Func<IZitadelTokenSource?> tokens, string? endpoint,
        int maxEvaluations, ZitadelIdEncoding idEncoding, TimeSpan? timeout)
    {
        if (endpoint is not null && !IsEndpoint(endpoint)) throw ZitadelAuthException.Config("endpoint");
        if (maxEvaluations < 1) throw ZitadelAuthException.Config("maxEvaluations");
        _issuer = issuer;
        _services = services;
        _tokens = tokens;
        _endpoint = endpoint;
        _max = maxEvaluations;
        _encoding = idEncoding;
        _timeout = timeout ?? services.Timeout;
    }

    public IReadOnlyList<string> Answers => ["action"];

    private static bool IsEndpoint(string? value) =>
        value is not null && ZitadelServerMetadata.IsSecureUrl(value) && new Uri(value).UserInfo.Length == 0;

    public Task<IReadOnlyList<ZitadelAnswer>> DecideAsync(IReadOnlyList<ZitadelQuestion> questions, CancellationToken cancellationToken = default) =>
        EvaluateAllAsync([.. questions.Select(q =>
        {
            if (q.Subject.Kind != "action" || q.Object is null) throw ZitadelAuthException.Config("decider");
            var context = q.Team is { } team ? new JsonObject { ["team"] = team.Value } : [];
            return new ZitadelEvaluation(new("identity", q.Principal.Id.Value), q.Subject.Value, new(q.Object.Type, q.Object.Id), context);
        })], cancellationToken);

    /// <summary>Stops at the first denial.</summary>
    public Task<IReadOnlyList<ZitadelAnswer>> EvaluateAsync(IReadOnlyList<ZitadelEvaluation> questions, CancellationToken cancellationToken = default) =>
        AskAsync("deny_on_first_deny", questions, cancellationToken);

    public Task<IReadOnlyList<ZitadelAnswer>> EvaluateAllAsync(IReadOnlyList<ZitadelEvaluation> questions, CancellationToken cancellationToken = default) =>
        AskAsync("execute_all", questions, cancellationToken);

    private async Task<IReadOnlyList<ZitadelAnswer>> AskAsync(string semantic, IReadOnlyList<ZitadelEvaluation> questions, CancellationToken cancellationToken)
    {
        if (questions.Count == 0) return [];
        if (questions.Count > _max) throw ZitadelAuthException.Config("maxEvaluations");
        JsonObject Entity(ZitadelEntity e) => new() { ["type"] = Encode(e.Type), ["id"] = Encode(e.Id) };
        var evaluations = questions.Select(q => new JsonObject
        {
            ["subject"] = Entity(q.Subject),
            ["action"] = new JsonObject { ["name"] = q.Action },
            ["resource"] = Entity(q.Resource),
            ["context"] = q.Context.DeepClone(),
        }).ToList();
        var endpoints = await FindAsync(cancellationToken).ConfigureAwait(false);
        if (evaluations.Count > 1 && endpoints.All is not null)
        {
            var body = new JsonObject
            {
                ["evaluations"] = new JsonArray([.. evaluations.Select(e => e.DeepClone())]),
                ["options"] = new JsonObject { ["evaluations_semantic"] = semantic },
            };
            if (await CallAsync(endpoints.All, body, true, cancellationToken).ConfigureAwait(false) is { } answer)
            {
                var found = answer.TryGetProperty("evaluations", out var list) && list.ValueKind == JsonValueKind.Array
                    ? list.EnumerateArray().Select(AnswerOf).ToList() : [];
                var stopped = semantic == "deny_on_first_deny" && found.Count > 0 && !found[^1].Allowed;
                if (found.Count > questions.Count || (found.Count < questions.Count && !stopped)) throw new ZitadelAuthException(ZitadelErrorCode.ServerUnavailable);
                return [.. questions.Select((_, at) => at < found.Count ? found[at] : new ZitadelAnswer(false))];
            }
        }
        var answers = new List<ZitadelAnswer>();
        foreach (var one in evaluations)
            answers.Add(AnswerOf((await CallAsync(endpoints.One, one, false, cancellationToken).ConfigureAwait(false))!.Value));
        return answers;
    }

    private static ZitadelAnswer AnswerOf(JsonElement value) =>
        value.ValueKind == JsonValueKind.Object && value.TryGetProperty("decision", out var decision)
        && decision.ValueKind is JsonValueKind.True or JsonValueKind.False
            ? new(decision.GetBoolean()) : throw new ZitadelAuthException(ZitadelErrorCode.ServerUnavailable);

    // The white space of JavaScript, so that every library writes one ID the same way.
    private const string Spaces = "\t\n\v\f\r \u00a0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000\ufeff";

    private string Encode(string value)
    {
        if (_encoding != ZitadelIdEncoding.OpenFga) return value;
        var result = new StringBuilder();
        foreach (var c in value)
            if (c is ':' or '#' or '@' or '%' || Spaces.Contains(c)) result.Append(Uri.EscapeDataString(c.ToString()));
            else result.Append(c);
        return result.ToString();
    }

    private async Task<Endpoints> FindAsync(CancellationToken cancellationToken)
    {
        if (_endpoint?.TrimEnd('/') is { } given) return new($"{given}/access/v1/evaluation", $"{given}/access/v1/evaluations");
        if (_endpoints is not null) return _endpoints;
        var url = new Uri(_issuer);
        var path = url.AbsolutePath.EndsWith('/') ? url.AbsolutePath[..^1] : url.AbsolutePath;
        var address = $"{url.GetLeftPart(UriPartial.Authority)}/.well-known/authzen-configuration{path}";
        var document = new ZitadelClaims((await CallAsync(address, null, false, cancellationToken).ConfigureAwait(false))!.Value);
        if (document.String("policy_decision_point") is not { } point || point.TrimEnd('/') != _issuer.TrimEnd('/'))
            throw ZitadelAuthException.Config("policy_decision_point");
        var one = document.String("access_evaluation_endpoint");
        var all = document.String("access_evaluations_endpoint");
        if (!IsEndpoint(one) || !(document.Get("access_evaluations_endpoint") is null || IsEndpoint(all)))
            throw ZitadelAuthException.Config("authzen configuration");
        return _endpoints = new(one!, all);
    }

    private async Task<JsonElement?> CallAsync(string url, JsonObject? body, bool optional, CancellationToken cancellationToken)
    {
        HttpResponseMessage response;
        JsonElement? value = null;
        try
        {
            using var request = new HttpRequestMessage(body is null ? HttpMethod.Get : HttpMethod.Post, url);
            request.Headers.Add("accept", "application/json");
            if (body is not null)
            {
                request.Content = new StringContent(body.ToJsonString(), Encoding.UTF8, "application/json");
                if (_tokens() is { } source)
                {
                    var token = await source.TokenAsync(cancellationToken).ConfigureAwait(false);
                    // A token that is bound to a key goes with its proof.
                    if (source.Proof is { } proof) await proof.ProveAsync(request, token, null, cancellationToken).ConfigureAwait(false);
                    else request.Headers.TryAddWithoutValidation("authorization", $"Bearer {token.Reveal()}");
                }
            }
            (response, var text) = await _services.SendAsync(request, cancellationToken, _timeout).ConfigureAwait(false);
            if ((int)response.StatusCode == 200)
            {
                using var document = JsonDocument.Parse(text);
                value = document.RootElement.Clone();
            }
        }
        catch (Exception cause) when (cause is not ZitadelAuthException)
        {
            cancellationToken.ThrowIfCancellationRequested();
            throw new ZitadelAuthException(ZitadelErrorCode.ServerUnavailable, cause: cause);
        }
        if (optional && (int)response.StatusCode == 404) return null;
        return value is { ValueKind: JsonValueKind.Object } found ? found
            : throw new ZitadelAuthException((int)response.StatusCode >= 500 ? ZitadelErrorCode.ServerUnavailable : ZitadelErrorCode.ServerRefused);
    }
}
