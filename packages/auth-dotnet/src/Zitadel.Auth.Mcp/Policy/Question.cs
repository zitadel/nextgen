using System.Security.Cryptography;
using System.Text;
using System.Text.Json;
using System.Text.Json.Nodes;

namespace Zitadel.Auth.Mcp;

/// <summary>A question that the user answers on a page of the application.</summary>
public sealed record ZitadelUrlQuestion(string Path, string Message, int TtlSeconds = 600);

/// <summary>Either the question is answered, or the tool returns <see cref="Result"/>.</summary>
public sealed record ZitadelUrlQuestionState(bool Answered, JsonObject? Result = null);

/// <summary>What a tool handler knows about its call.</summary>
public sealed record ZitadelToolContext(ZitadelPrincipal? Principal, object? ToolName, JsonNode? Arguments, bool OpensLinks = false);

public sealed class ZitadelUrlAnswer
{
    private readonly Func<CancellationToken, Task> _complete;
    internal ZitadelUrlAnswer(Func<CancellationToken, Task> complete) => _complete = complete;
    public Task CompleteAsync(CancellationToken cancellationToken = default) => _complete(cancellationToken);
}

internal sealed class UrlQuestions(ZitadelAuth auth, string resourceUrl)
{
    private const int MaximumSeconds = 3600;
    private readonly Uri _origin = new(new Uri(resourceUrl).GetLeftPart(UriPartial.Authority));

    private ZitadelSealer Sealer() => new(auth.Config.Secrets ?? throw ZitadelAuthException.Config("secrets"));

    private static JsonNode? Stable(JsonNode? value) => value switch
    {
        JsonObject o => new JsonObject(o.OrderBy(m => m.Key, StringComparer.Ordinal).Select(m => KeyValuePair.Create(m.Key, Stable(m.Value)))),
        JsonArray a => new JsonArray([.. a.Select(Stable)]),
        _ => value?.DeepClone(),
    };

    public async Task<ZitadelUrlQuestionState> AskAsync(ZitadelToolContext context, ZitadelUrlQuestion question, CancellationToken cancellationToken)
    {
        if (context.Principal is not { } principal || context.ToolName is not string name)
            throw new ZitadelAuthException(ZitadelErrorCode.LoginRequired);
        var (path, message, ttl) = question;
        if (string.IsNullOrEmpty(message) || ttl <= 0 || ttl > MaximumSeconds || !path.StartsWith('/')
            || (path.Length > 1 && path[1] is '/' or '\\') || path.Contains('\\')
            || !Uri.TryCreate(_origin, path, out var page) || page.GetLeftPart(UriPartial.Authority) != _origin.GetLeftPart(UriPartial.Authority))
            throw ZitadelAuthException.Config("question");
        var sealer = Sealer();
        var bound = new JsonArray(auth.Issuer, principal.Id.Value, name, Stable(context.Arguments), path).ToJsonString();
        var id = Convert.ToHexStringLower(SHA256.HashData(Encoding.UTF8.GetBytes(bound)));
        var key = $"zitadel:mcp:question:{id}";
        var (cache, clock) = (auth.Services.Cache, auth.Services.Clock);
        var answer = await cache.GetAsync($"{key}:answered", cancellationToken).ConfigureAwait(false);
        if (answer is not null && await cache.AddIfAbsentAsync($"{key}:used:{answer}", TimeSpan.FromSeconds(MaximumSeconds), cancellationToken).ConfigureAwait(false))
            return new(true);
        var value = new JsonObject { ["key"] = key, ["user"] = principal.Id.Value, ["expires"] = clock.Now().ToUnixTimeSeconds() + ttl };
        var url = $"{page.AbsoluteUri}{(page.Query.Length > 0 ? "&" : "?")}question={Uri.EscapeDataString(sealer.Seal("mcp-question", value.ToJsonString()))}";
        var elicitation = id[..32];
        if (!context.OpensLinks)
        {
            return new(false, new JsonObject
            {
                ["content"] = new JsonArray(new JsonObject { ["type"] = "text", ["text"] = $"{message}\n{url}\nThen try again." }),
                ["isError"] = true,
            });
        }
        return new(false, new JsonObject
        {
            ["resultType"] = "input_required",
            ["inputRequests"] = new JsonObject
            {
                ["url"] = new JsonObject
                {
                    ["method"] = "elicitation/create",
                    ["params"] = new JsonObject { ["mode"] = "url", ["message"] = message, ["url"] = url, ["elicitationId"] = elicitation },
                },
            },
            ["requestState"] = elicitation,
        });
    }

    public ZitadelUrlQuestionState AskConsent(ZitadelToolContext context, ZitadelAuthException error, IReadOnlyList<string> consentOrigins)
    {
        var link = ConsentLink(error.ConsentUrl, consentOrigins);
        if (link is null || !context.OpensLinks)
        {
            var text = link is null
                ? "This app needs the user's consent, and no consent page can be offered. Give consent, then try again."
                : "This app needs the user's consent. This client cannot open links, so give consent in a browser, then try again.";
            return new(false, new JsonObject
            {
                ["content"] = new JsonArray(new JsonObject { ["type"] = "text", ["text"] = text }),
                ["isError"] = true,
            });
        }
        var message = string.IsNullOrWhiteSpace(error.ConsentCause) ? "Give consent to this app, then try again." : error.ConsentCause;
        var elicitation = Convert.ToHexStringLower(RandomNumberGenerator.GetBytes(16));
        return new(false, new JsonObject
        {
            ["resultType"] = "input_required",
            ["inputRequests"] = new JsonObject
            {
                ["url"] = new JsonObject
                {
                    ["method"] = "elicitation/create",
                    ["params"] = new JsonObject { ["mode"] = "url", ["message"] = message, ["url"] = link.AbsoluteUri, ["elicitationId"] = elicitation },
                },
            },
            ["requestState"] = elicitation,
        });
    }

    private Uri? ConsentLink(Uri? link, IReadOnlyList<string> consentOrigins)
    {
        if (link is null || link.Scheme != Uri.UriSchemeHttps || link.UserInfo.Length > 0) return null;
        var allowed = new[] { auth.Config.Issuer }.Concat(consentOrigins)
            .Where(o => Uri.TryCreate(o, UriKind.Absolute, out var origin) && origin.Scheme == Uri.UriSchemeHttps)
            .Select(o => new Uri(o).GetLeftPart(UriPartial.Authority));
        return allowed.Contains(link.GetLeftPart(UriPartial.Authority), StringComparer.OrdinalIgnoreCase) ? link : null;
    }

    public async Task<ZitadelUrlAnswer> AnswerAsync(HttpRequestMessage request, CancellationToken cancellationToken)
    {
        static ZitadelAuthException Invalid() => new(ZitadelErrorCode.CallbackInvalid);
        var sealedValue = Query.Parse(request.RequestUri!.Query).Get("question");
        var plain = string.IsNullOrEmpty(sealedValue) ? null : Sealer().Open("mcp-question", sealedValue);
        if (plain is null) throw Invalid();
        using var document = JsonDocument.Parse(plain);
        var question = new ZitadelClaims(document.RootElement);
        var (key, user, expires) = (question.String("key")!, question.String("user")!, question.Time("expires") ?? 0);
        var (cache, clock) = (auth.Services.Cache, auth.Services.Clock);
        long Left() => expires - clock.Now().ToUnixTimeSeconds();
        if (Left() <= 0) throw Invalid();
        var session = Guarding.CarriesToken(request) ? null : await auth.Sessions.LoadAsync(request, cancellationToken).ConfigureAwait(false);
        if (session is null) throw new ZitadelAuthException(ZitadelErrorCode.LoginRequired);
        if (session.UserId.Value != user) throw new ZitadelAuthException(ZitadelErrorCode.PermissionMissing);
        return new(async token =>
        {
            if (Left() <= 0) throw Invalid();
            await cache.PutAsync($"{key}:answered", Values.Random(auth.Services.Random), TimeSpan.FromSeconds(Left()), token).ConfigureAwait(false);
        });
    }
}
