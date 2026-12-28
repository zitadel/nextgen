using System.Diagnostics;
using System.Diagnostics.Metrics;

namespace Zitadel.Auth;

/// <summary>
/// Names of the spans, attributes and metrics. Listen to the activity source and the meter named
/// <c>Zitadel.Auth</c> to collect them. No attribute holds a token or a secret.
/// </summary>
public static class ZitadelAttributes
{
    public const string SourceName = "Zitadel.Auth";
    public const string SpanLoginStart = "zitadel.login.start";
    public const string SpanLoginCallback = "zitadel.login.callback";
    public const string SpanSessionRenew = "zitadel.session.renew";
    public const string SpanLogoutStart = "zitadel.logout.start";
    public const string SpanLogoutReceive = "zitadel.logout.receive";
    public const string SpanTokenVerify = "zitadel.token.verify";
    public const string SpanTokenIntrospect = "zitadel.token.introspect";
    public const string SpanKeysFetch = "zitadel.keys.fetch";
    public const string SpanMetadataFetch = "zitadel.metadata.fetch";
    public const string SpanTokenRequest = "zitadel.token.request";
    public const string SpanGuardDecide = "zitadel.guard.decide";
    public const string SpanMcpCall = "zitadel.mcp.call";
    public const string Operation = "zitadel.operation";
    public const string ErrorCode = "zitadel.error.code";
    public const string ServerAddress = "server.address";
    public const string StatusCode = "http.response.status_code";
    public const string AuthorizeSteps = "zitadel.authorize.steps";
    public const string RenewalResult = "zitadel.renewal.result";
    public const string LogoutRevoke = "zitadel.logout.revoke";
    public const string LogoutKind = "zitadel.logout.kind";
    public const string TokenKind = "zitadel.token.kind";
    public const string KeysReason = "zitadel.keys.reason";
    public const string GrantType = "zitadel.grant.type";
    public const string ServerError = "zitadel.server.error";
    public const string GuardName = "zitadel.guard.name";
    public const string GuardResult = "zitadel.guard.result";
    public const string McpMethod = "mcp.method.name";
    public const string McpTool = "zitadel.mcp.tool";
    public const string CacheKind = "zitadel.cache.kind";
    public const string CacheResult = "zitadel.cache.result";
    public const string ProofKind = "zitadel.proof.kind";
    public const string MetricDuration = "zitadel.auth.duration";
    public const string MetricTokenRequests = "zitadel.auth.token.requests";
    public const string MetricSessionRenewals = "zitadel.auth.session.renewals";
    public const string MetricGuardResults = "zitadel.auth.guard.results";
    public const string MetricKeysFetches = "zitadel.auth.keys.fetches";
    public const string MetricCacheLookups = "zitadel.auth.cache.lookups";
    public const string MetricProofsRepeated = "zitadel.auth.proofs.repeated";
}

internal static class Telemetry
{
    private static readonly ActivitySource Source = new(ZitadelAttributes.SourceName);
    private static readonly Meter Meter = new(ZitadelAttributes.SourceName);
    private static readonly Histogram<double> Duration = Meter.CreateHistogram<double>(ZitadelAttributes.MetricDuration, "s");
    private static readonly Dictionary<string, Counter<long>> Counters = new[]
    {
        ZitadelAttributes.MetricTokenRequests, ZitadelAttributes.MetricSessionRenewals, ZitadelAttributes.MetricGuardResults,
        ZitadelAttributes.MetricKeysFetches, ZitadelAttributes.MetricCacheLookups, ZitadelAttributes.MetricProofsRepeated,
    }.ToDictionary(name => name, name => Meter.CreateCounter<long>(name));

    public static void Count(string metric, params (string, object?)[] tags) =>
        Counters[metric].Add(1, tags.Select(tag => new KeyValuePair<string, object?>(tag.Item1, tag.Item2)).ToArray());

    public static async Task<T> Observe<T>(string span, Func<Activity?, Task<T>> job, params (string, object?)[] tags)
    {
        using var activity = Source.StartActivity(span);
        foreach (var (name, value) in tags) activity?.SetTag(name, value);
        var start = Stopwatch.GetTimestamp();
        string? code = null;
        try
        {
            return await job(activity).ConfigureAwait(false);
        }
        catch (Exception error)
        {
            code = (error as ZitadelAuthException)?.Code ?? error.GetType().Name;
            activity?.SetTag(ZitadelAttributes.ErrorCode, code);
            activity?.SetStatus(ActivityStatusCode.Error);
            throw;
        }
        finally
        {
            Duration.Record(Stopwatch.GetElapsedTime(start).TotalSeconds,
                new(ZitadelAttributes.Operation, span), new(ZitadelAttributes.ErrorCode, code));
        }
    }

    public static string Host(string url) => Uri.TryCreate(url, UriKind.Absolute, out var parsed) ? parsed.Host : "";
}
