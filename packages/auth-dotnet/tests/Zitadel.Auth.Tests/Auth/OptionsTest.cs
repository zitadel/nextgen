using static Zitadel.Auth.Tests.Support;

namespace Zitadel.Auth.Tests;

public class OptionsTest
{
    private sealed class Receiver : IZitadelLogoutReceiver
    {
        public Task<HttpResponseMessage> ReceiveAsync(HttpRequestMessage request, CancellationToken cancellationToken = default) =>
            Task.FromResult(new HttpResponseMessage());
    }

    private sealed class Proofs : IZitadelProofSender
    {
        public Task ProveAsync(HttpRequestMessage request, ZitadelAccessToken? token, string? nonce,
            CancellationToken cancellationToken = default) => Task.CompletedTask;
    }

    [Theory]
    [InlineData("logout-messages", true)]
    [InlineData("/logout", false)]
    public void RefusesEachLogoutReceiverThatCannotWork(string path, bool withoutHandler)
    {
        var receivers = new Dictionary<string, IZitadelLogoutReceiver> { [path] = withoutHandler ? null! : new Receiver() };
        Field("logoutReceivers", () => new ZitadelAuth(new ZitadelFakeIssuer().Config(), new() { LogoutReceivers = receivers }));
    }

    [Fact]
    public void BuildsWithAnEs256Key()
    {
        var issuer = new ZitadelFakeIssuer();
        var auth = new ZitadelAuth(issuer.Config(), issuer.Options() with { Dpop = ZitadelFakes.Signer() });
        Assert.IsType<ZitadelDPoPSender>(auth.Tokens.Service().Proof);
    }

    [Fact]
    public void RefusesAnRs256Key()
    {
        var issuer = new ZitadelFakeIssuer();
        using var rsa = System.Security.Cryptography.RSA.Create(2048);
        Field("dpop", () => new ZitadelAuth(issuer.Config(), new() { Dpop = new ZitadelPemSigner(rsa.ExportPkcs8PrivateKeyPem()) }));
    }

    [Fact]
    public void RefusesTwoProofs() =>
        Field("proofSender", () => new ZitadelAuth(new ZitadelFakeIssuer().Config(), new() { Dpop = ZitadelFakes.Signer(), ProofSender = new Proofs() }));
}
