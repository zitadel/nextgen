using System.Net;
using System.Text;
using static Zitadel.Auth.Tests.Support;

namespace Zitadel.Auth.Tests;

public class AuthorizedClientTest
{
    private const string Url = "https://api.example/orders";

    private sealed class Source(IZitadelProofSender? proof = null) : IZitadelTokenSource
    {
        public ValueTask<ZitadelAccessToken> TokenAsync(CancellationToken cancellationToken = default) => new(ZitadelFakes.User().AccessToken());
        public IZitadelProofSender? Proof => proof;
    }

    private sealed class Marker(string value) : IZitadelProofSender
    {
        public Task ProveAsync(HttpRequestMessage request, ZitadelAccessToken? token, string? nonce, CancellationToken cancellationToken = default)
        {
            request.Headers.Add("x-proof", value);
            return Task.CompletedTask;
        }
    }

    private sealed record Sent(string? Authorization, string? Proof, string? Dpop, string Body);

    private static string? Header(HttpRequestMessage request, string name) =>
        request.Headers.TryGetValues(name, out var values) ? string.Join(",", values) : null;

    private static Stub Recording(List<Sent> seen, Func<Sent, HttpResponseMessage>? answer = null) => new(async request =>
    {
        var sent = new Sent(Header(request, "authorization"), Header(request, "x-proof"), Header(request, "dpop"),
            request.Content is null ? "" : await request.Content.ReadAsStringAsync());
        seen.Add(sent);
        return answer?.Invoke(sent) ?? new HttpResponseMessage();
    });

    private static HttpClient Client(List<Sent> seen, IZitadelTokenSource? source = null, string[]? origins = null,
        IZitadelProofSender? proof = null) => new(new ZitadelAuthorizedClient(source ?? new Source(), origins, proof, Recording(seen)));

    public class ClientSendsTheTokenToOneOriginOnly
    {
        [Fact]
        public async Task AddsTheTokenAndRefusesRedirects()
        {
            var seen = new List<Sent>();
            await Client(seen).GetAsync(Url);
            Assert.Equal("Bearer fake-access-token", seen[0].Authorization);
            var sockets = new SocketsHttpHandler();
            using var api = new ZitadelAuthorizedClient(new Source(), inner: sockets);
            Assert.False(sockets.AllowAutoRedirect);
        }

        [Fact]
        public async Task NeverSendsTheTokenToAnotherOrigin()
        {
            var seen = new List<Sent>();
            await Client(seen, origins: ["https://api.example"]).GetAsync("https://evil.example/");
            Assert.Null(seen[0].Authorization);
        }

        [Fact]
        public async Task AppliesAProof()
        {
            var seen = new List<Sent>();
            await Client(seen, proof: new Marker("1")).GetAsync(Url);
            Assert.Equal("1", seen[0].Proof);
        }

        [Fact]
        public async Task AddsTheProofOfTheApplicationToAnAuthorizedFetch()
        {
            var seen = new List<Sent>();
            await Client(seen, new Source(new Marker("yes"))).GetAsync("https://api.example.com/");
            Assert.Equal("yes", seen[0].Proof);
        }

        [Fact]
        public async Task RefusesPlainHttpAndKeepsOtherOriginsWithoutAToken()
        {
            var seen = new List<Sent>();
            var api = Client(seen);
            await api.GetAsync(Url);
            await api.GetAsync("https://other.example/");
            Assert.Equal(["Bearer fake-access-token", null], seen.Select(s => s.Authorization));
            var error = await CodeAsync("config_invalid", () => Client(seen).GetAsync("http://api.example/"));
            Assert.Equal("resource", error.Field);
            Assert.Equal(2, seen.Count);
        }
    }

    // An API that asks for the nonce n-1, and at /always for one more each time.
    private static (HttpClient Api, List<Sent> Seen, ZitadelDPoPSender Sender) Proven()
    {
        var seen = new List<Sent>();
        var sender = new ZitadelDPoPSender(ZitadelFakes.Signer());
        var inner = new Stub(async request =>
        {
            var sent = new Sent(Header(request, "authorization"), null, Header(request, "dpop"),
                request.Content is null ? "" : await request.Content.ReadAsStringAsync());
            seen.Add(sent);
            if (ZitadelJwt.Peek(sent.Dpop!).String("nonce") == "n-1" && !request.RequestUri!.AbsolutePath.EndsWith("/always", StringComparison.Ordinal))
                return new HttpResponseMessage { Content = new StringContent(sent.Body) };
            var refused = new HttpResponseMessage(HttpStatusCode.Unauthorized);
            refused.Headers.Add("dpop-nonce", "n-1");
            refused.Headers.TryAddWithoutValidation("www-authenticate", "Bearer, DPoP error=\"use_dpop_nonce\", algs=\"ES256\"");
            return refused;
        });
        return (new HttpClient(new ZitadelAuthorizedClient(new Source(), proof: sender, inner: inner)), seen, sender);
    }

    public class ClientSendsAProofAndTheNonce
    {
        [Fact]
        public async Task LearnsTheNonceSendsTheBodyAgainAndKeepsTheNonce()
        {
            var (api, seen, _) = Proven();
            var first = await api.PostAsync(Url, new StringContent("order", Encoding.UTF8));
            Assert.Equal("order", await first.Content.ReadAsStringAsync());
            Assert.Equal(2, seen.Count);
            Assert.Equal("DPoP fake-access-token", seen[1].Authorization);
            Assert.Equal(HttpStatusCode.OK, (await api.GetAsync(Url)).StatusCode);
            Assert.Equal(3, seen.Count);
            Assert.Equal(3, seen.Select(s => ZitadelJwt.Peek(s.Dpop!).String("jti")).Distinct().Count());
        }

        [Fact]
        public async Task TriesOnlyOnceMore()
        {
            var (api, seen, _) = Proven();
            Assert.Equal(HttpStatusCode.Unauthorized, (await api.GetAsync($"{Url}/always")).StatusCode);
            Assert.Equal(2, seen.Count);
        }

        // .NET buffers the body before the first attempt, so a stream is sent again in full.
        [Fact]
        public async Task SendsAStreamAgainInFull()
        {
            var (api, seen, _) = Proven();
            var body = new StreamContent(new MemoryStream(Encoding.UTF8.GetBytes("order")));
            Assert.Equal(HttpStatusCode.OK, (await api.PostAsync(Url, body)).StatusCode);
            Assert.Equal(["order", "order"], seen.Select(s => s.Body));
        }
    }

    public class AProofNeverGoesToAnotherOrigin
    {
        [Fact]
        public async Task SendsNeitherTheTokenNorAProofThere()
        {
            var seen = new List<Sent>();
            await Client(seen, origins: ["https://api.example"], proof: new ZitadelDPoPSender(ZitadelFakes.Signer()))
                .GetAsync("https://evil.example/");
            Assert.Null(seen[0].Authorization);
            Assert.Null(seen[0].Dpop);
        }
    }
}
