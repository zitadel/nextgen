using System.Collections.Concurrent;
using System.Text.RegularExpressions;

namespace Zitadel.Auth;

/// <summary>Adds the token of a source to requests of an <see cref="HttpClient"/>, for one origin only.</summary>
public sealed partial class ZitadelAuthorizedClient : DelegatingHandler
{
    private readonly IZitadelTokenSource _source;
    private readonly IZitadelProofSender? _proof;
    private readonly HashSet<string> _origins;
    private readonly ConcurrentDictionary<string, string> _nonces = new();

    public ZitadelAuthorizedClient(IZitadelTokenSource source, IEnumerable<string>? origins = null, IZitadelProofSender? proof = null,
        HttpMessageHandler? inner = null) : base(ZitadelServices.NoRedirects(inner ?? new SocketsHttpHandler { UseCookies = false }))
    {
        _source = source;
        _proof = proof;
        _origins = [.. (origins ?? []).Select(o => new Uri(o).GetLeftPart(UriPartial.Authority))];
    }

    [GeneratedRegex("""(?:^|[ ,])error=(?:"use_dpop_nonce"|use_dpop_nonce(?![\w-]))""")]
    private static partial Regex UseNonce();

    protected override async Task<HttpResponseMessage> SendAsync(HttpRequestMessage request, CancellationToken cancellationToken)
    {
        var url = request.RequestUri!;
        var origin = url.GetLeftPart(UriPartial.Authority);
        bool own;
        lock (_origins)
        {
            // Without a list, the first request names the only origin.
            if (_origins.Count == 0) _origins.Add(origin);
            own = _origins.Contains(origin);
        }
        // Another origin gets the request as it is, without the token.
        if (!own) return await base.SendAsync(request, cancellationToken).ConfigureAwait(false);
        if (!ZitadelServerMetadata.IsSecureUrl(url.AbsoluteUri)) throw ZitadelAuthException.Config("resource");
        var token = await _source.TokenAsync(cancellationToken).ConfigureAwait(false);
        var proof = _proof ?? _source.Proof;
        if (proof is null)
        {
            Messages.SetHeader(request, "authorization", $"Bearer {token.Reveal()}");
            return await base.SendAsync(request, cancellationToken).ConfigureAwait(false);
        }
        if (request.Content is not null) await request.Content.LoadIntoBufferAsync(cancellationToken).ConfigureAwait(false);
        var response = await AttemptAsync().ConfigureAwait(false);
        if (proof is ZitadelDPoPSender && (int)response.StatusCode == 401 && response.Headers.Contains("dpop-nonce")
            && UseNonce().IsMatch(response.Headers.WwwAuthenticate.ToString()))
        {
            response.Dispose();
            response = await AttemptAsync().ConfigureAwait(false);
        }
        return response;

        async Task<HttpResponseMessage> AttemptAsync()
        {
            await proof.ProveAsync(request, token, _nonces.GetValueOrDefault(origin), cancellationToken).ConfigureAwait(false);
            var answer = await base.SendAsync(request, cancellationToken).ConfigureAwait(false);
            if (answer.Headers.TryGetValues("dpop-nonce", out var nonce)) _nonces[origin] = nonce.First();
            return answer;
        }
    }
}
