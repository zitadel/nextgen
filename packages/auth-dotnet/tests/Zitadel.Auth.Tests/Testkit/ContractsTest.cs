using System.Text.Json.Nodes;
namespace Zitadel.Auth.Tests;

public class ContractsTest
{
    private static readonly IZitadelSigner Signer = ZitadelFakes.Signer("k1");
    private static readonly ZitadelSecret Secret = ZitadelSecret.From(new string('s', 32));
    private static readonly ZitadelLifetime Lifetime = new(TimeSpan.FromHours(1), TimeSpan.FromDays(1));
    private static readonly ZitadelFakeIssuer Issuer = new();
    private static readonly ZitadelAuth Auth = new(Issuer.Config(), Issuer.Options());

    private static async Task RunAsync(params IReadOnlyList<ZitadelContractCase>[] lists)
    {
        foreach (var one in lists.SelectMany(list => list)) await one.RunAsync();
    }

    private sealed class Keeps : IZitadelLoginHook
    {
        public Task<ZitadelUserSession> AfterLoginAsync(ZitadelUserSession session, CancellationToken cancellationToken = default) =>
            Task.FromResult(session);
    }

    public class ApplicationContracts
    {
        [Fact]
        public Task TokenSource() => RunAsync(ZitadelContracts.TokenSource(() => Auth.Tokens.Service()));

        [Fact]
        public Task LoginHook() => RunAsync(ZitadelContracts.LoginHook(() => new Keeps()));

        [Fact]
        public Task LogoutReceiver() => RunAsync(ZitadelContracts.LogoutReceiver(() => new ZitadelAuth(Issuer.Config(), Issuer.Options() with
        {
            SessionSource = new ZitadelStoredSession(new ZitadelSealer([Secret]), Lifetime, new ZitadelMemoryStore()),
        }).Logout.BackChannel()));

        [Fact]
        public async Task TokenVerifier()
        {
            var token = ZitadelAccessToken.From(await Issuer.TokenAsync());
            await RunAsync(ZitadelContracts.TokenVerifier(
                () => new ZitadelLocalVerifier(_ => Task.FromResult(new ZitadelKeySet($"{Issuer.Issuer}/keys", Auth.Services)),
                    new ZitadelV4Dialect(), Issuer.Clock),
                token, new(ZitadelIssuer.From(Issuer.Issuer), [ZitadelAudience.From(Issuer.ClientId)])));
        }

        [Fact]
        public Task Guard() => RunAsync(ZitadelContracts.Guard(() => Auth.Guards.Login()));

        [Fact]
        public Task Dialects() => RunAsync(ZitadelContracts.Dialect(() => new ZitadelV4Dialect()),
            ZitadelContracts.Dialect(() => new ZitadelV5Dialect()));
    }

    public class CredentialAndGrantContracts
    {
        [Fact]
        public Task Credentials() => RunAsync(
            ZitadelContracts.Credential(() => new ZitadelPublicCredential(ZitadelClientId.From("c"))),
            ZitadelContracts.Credential(() => new ZitadelSecretCredential(ZitadelClientId.From("c"), Secret)));

        [Fact]
        public Task Grants() => RunAsync(
            ZitadelContracts.Grant(() => new ZitadelServiceGrant()),
            ZitadelContracts.Grant(() => new ZitadelCodeGrant("c", "v", "https://app.example.com/cb")),
            ZitadelContracts.Grant(() => new ZitadelRefreshGrant(ZitadelRefreshToken.From("r"))),
            ZitadelContracts.Grant(() => new ZitadelAssertionGrant(Signer, "u", "https://id.example.com")));
    }

    public class DeciderContract
    {
        [Fact]
        public Task Decider() => RunAsync(ZitadelContracts.Decider(() => new ZitadelRoleDecider(),
            [new(ZitadelFakes.User().Principal(new ZitadelV4Dialect()), ZitadelRole.From("r"))]));
    }

    public class KeyContracts
    {
        [Fact]
        public Task SignerContract() => RunAsync(ZitadelContracts.Signer(() => Signer));

        [Fact]
        public Task Decrypter()
        {
            using var rsa = System.Security.Cryptography.RSA.Create(2048);
            var pem = rsa.ExportPkcs8PrivateKeyPem();
            var token = new TestKeys.Jwe("RSA-OAEP-256", "A256GCM", _ => """{"alg":"RSA-OAEP-256","enc":"A256GCM"}""") { Rsa = rsa }.Seal();
            return RunAsync(ZitadelContracts.Decrypter(() => new ZitadelPemDecrypter(pem), token, "hello"));
        }
    }

    public class PortContracts
    {
        [Fact]
        public Task Ports() => RunAsync(
            ZitadelContracts.Cache(() => new ZitadelMemoryCache()),
            ZitadelContracts.Locker(() => new ZitadelMemoryLocker()),
            ZitadelContracts.Clock(() => Support.Clock(1)));

        private sealed class AddsTwice : IZitadelCache
        {
            private readonly ZitadelMemoryCache _inner = new();
            public ValueTask<string?> GetAsync(string key, CancellationToken cancellationToken = default) => _inner.GetAsync(key, cancellationToken);
            public ValueTask PutAsync(string key, string value, TimeSpan life, CancellationToken cancellationToken = default) =>
                _inner.PutAsync(key, value, life, cancellationToken);
            public ValueTask<bool> AddIfAbsentAsync(string key, TimeSpan life, CancellationToken cancellationToken = default) => new(true);

            public ValueTask<ZitadelAddOutcome> AddWithinLimitAsync(string key, TimeSpan life, ZitadelQuota quota, CancellationToken cancellationToken = default) =>
                new(ZitadelAddOutcome.Added);
        }

        private sealed class PassesAll : IZitadelGuard
        {
            public string Name => "passes";
            public Task<ZitadelGuardResult> DecideAsync(HttpRequestMessage request, ZitadelGuardContext? context = null,
                CancellationToken cancellationToken = default) =>
                Task.FromResult<ZitadelGuardResult>(new ZitadelProceed(ZitadelFakes.User().Principal(new ZitadelV4Dialect())));
        }

        [Fact]
        public async Task FailsForAnImplementationThatBreaksARule()
        {
            var parallel = ZitadelContracts.Cache(() => new AddsTwice())[2];
            var error = await Assert.ThrowsAsync<InvalidOperationException>(parallel.RunAsync);
            Assert.Contains("not exactly one add won", error.Message);
            var guard = ZitadelContracts.Guard(() => new PassesAll())[0];
            error = await Assert.ThrowsAsync<InvalidOperationException>(guard.RunAsync);
            Assert.Contains("passes without a caller", error.Message);
        }
    }

    public class ProofAndStepContracts
    {
        [Fact]
        public Task Proofs() => RunAsync(
            ZitadelContracts.ProofSender(() => new ZitadelHttpSignatureSender(Signer)),
            ZitadelContracts.ProofChecker(() => new ZitadelHttpSignatureChecker([Signer.PublicKey()]),
                new ZitadelClaims(new System.Text.Json.Nodes.JsonObject().Element()), async () =>
                {
                    var request = new HttpRequestMessage(HttpMethod.Post, "https://api.example.com/") { Content = new StringContent("{}") };
                    await new ZitadelHttpSignatureSender(Signer).ProveAsync(request, null, null);
                    return request;
                }));

        [Fact]
        public Task Steps() => RunAsync(
            ZitadelContracts.AuthorizeStep(() => new ZitadelStateStep()),
            ZitadelContracts.AuthorizeStep(() => new ZitadelPkceStep()),
            ZitadelContracts.AuthorizeStep(() => new ZitadelIssuerStep()),
            ZitadelContracts.AuthorizeStep(() => new ZitadelResourceStep([ZitadelResourceUrl.From("https://api.example.com")])),
            ZitadelContracts.AuthorizeStep(() => new ZitadelAssuranceStep(new())));
    }

    public class SessionContracts
    {
        [Fact]
        public Task CookieSession() => RunAsync(ZitadelContracts.SessionSource(
            () => new ZitadelCookieSession(new ZitadelSealer([Secret]), Lifetime)));

        [Fact]
        public Task Stores() => RunAsync(
            ZitadelContracts.SessionStore(() => new ZitadelMemoryStore()),
            ZitadelContracts.SessionIndex(() => new ZitadelMemoryStore()));
    }
}
