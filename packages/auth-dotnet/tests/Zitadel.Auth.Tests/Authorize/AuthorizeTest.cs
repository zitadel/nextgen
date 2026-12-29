namespace Zitadel.Auth.Tests;

public class AuthorizeTest
{
    private static readonly ZitadelAuthorizeAnswer Answer = new([new("state", "s")], "s", "n", "v", "https://a.example", false);
    private static readonly ZitadelAuthorizeRequest Request = new([]);

    private static string? Param(ZitadelAuthorizeRequest request, string name) => request.Params.Where(p => p.Key == name).Select(p => p.Value).SingleOrDefault();

    private sealed class NoRandom : IZitadelRandom
    {
        public void Fill(Span<byte> target) => throw new InvalidOperationException("no random");
    }

    [Fact]
    public void KeepsTheInternalPartsOutOfThePublicModule() =>
        Assert.DoesNotContain(typeof(ZitadelPkceStep).Assembly.GetExportedTypes(), type => type.Name == "Values");

    [Fact]
    public async Task GivesTheChallengeOfTheRfc()
    {
        const string verifier = "dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk";
        Assert.True(Base64Url.TryDecode(verifier, out var bytes));
        var made = await new ZitadelPkceStep(new ZitadelFixedRandom(bytes)).PrepareAsync(Request, TestContext.Current.CancellationToken);
        Assert.Equal(verifier, made.Verifier);
        Assert.Equal("E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM", Param(made, "code_challenge"));
    }

    [Fact]
    public async Task AddsANewStateAndNonceWithoutChangingTheRequest()
    {
        var made = await new ZitadelStateStep().PrepareAsync(Request, TestContext.Current.CancellationToken);
        Assert.Equal(made.State, Param(made, "state"));
        Assert.NotEqual(made.State, made.Nonce);
        Assert.Empty(Request.Params);
    }

    [Fact]
    public async Task AcceptsTheStateOfTheAttempt() =>
        await new ZitadelStateStep().AcceptAsync(Answer, TestContext.Current.CancellationToken);

    [Theory]
    [InlineData("")]
    [InlineData("state=x")]
    [InlineData("state=s&state=s")]
    public async Task RefusesTheAnswer(string query) =>
        await Support.CodeAsync("callback_invalid", async () => await new ZitadelStateStep().AcceptAsync(Answer with { Params = Query.Parse(query) }));

    [Fact]
    public async Task FailsWithoutRandomBytes()
    {
        var error = await Assert.ThrowsAsync<InvalidOperationException>(() =>
            new ZitadelStateStep(new NoRandom()).PrepareAsync(Request, TestContext.Current.CancellationToken).AsTask());
        Assert.Equal("no random", error.Message);
    }

    [Fact]
    public async Task SendsTheS256ChallengeAndNeverTheVerifier()
    {
        var made = await new ZitadelPkceStep().PrepareAsync(Request, TestContext.Current.CancellationToken);
        Assert.Equal("S256", Param(made, "code_challenge_method"));
        Assert.Equal(ZitadelPkceStep.Challenge(made.Verifier), Param(made, "code_challenge"));
        Assert.DoesNotContain(made.Params, p => p.Value == made.Verifier);
    }

    [Fact]
    public async Task RefusesAnAnswerWithoutAVerifier() =>
        await Support.CodeAsync("callback_invalid", async () => await new ZitadelPkceStep().AcceptAsync(Answer with { Verifier = "" }));

    [Fact]
    public async Task AcceptsTheRightIssuerOrNoneIfNotAnnounced()
    {
        var step = new ZitadelIssuerStep();
        await step.AcceptAsync(Answer with { Params = [new("iss", "https://a.example")] }, TestContext.Current.CancellationToken);
        await step.AcceptAsync(Answer, TestContext.Current.CancellationToken);
    }

    [Fact]
    public async Task RefusesAnotherOrAMissingAnnouncedIssuer()
    {
        var step = new ZitadelIssuerStep();
        await Support.CodeAsync("issuer_mismatch", async () => await step.AcceptAsync(Answer with { Params = [new("iss", "https://a.example/")] }));
        await Support.CodeAsync("issuer_mismatch", async () => await step.AcceptAsync(Answer with { IssuerRequired = true }));
    }

    [Fact]
    public async Task AddTheirParameters()
    {
        var resource = await new ZitadelResourceStep([ZitadelResourceUrl.From("https://a/1"), ZitadelResourceUrl.From("https://a/2")])
            .PrepareAsync(Request, TestContext.Current.CancellationToken);
        Assert.Equal(2, resource.Params.Count(p => p.Key == "resource"));
        var made = await new ZitadelAssuranceStep(new(Mfa: true, MaxAgeSeconds: 60)).PrepareAsync(Request, TestContext.Current.CancellationToken);
        Assert.Equal("max_age=60&acr_values=mfa", Query.Format(made.Params));
    }

    [Fact]
    public void RefusesAMaximumAgeOf0() => Support.Field("maxAgeSeconds", () => new ZitadelAssuranceStep(new(MaxAgeSeconds: 0)));

    [Theory]
    [InlineData(true, null, null, null, "mfa", null, true)]
    [InlineData(true, null, null, "mfa", null, null, true)]
    [InlineData(true, null, null, null, "pwd", null, false)]
    [InlineData(false, null, "gold", "gold", null, null, true)]
    [InlineData(false, null, "gold", null, null, null, false)]
    [InlineData(false, 60, null, null, null, 50, true)]
    [InlineData(false, 10, null, null, null, 50, false)]
    [InlineData(false, 10, null, null, null, null, false)]
    public void AssuranceWithLoginGivesMet(bool mfa, int? maxAge, string? wantAcr, string? acr, string? amr, int? authTime, bool met)
    {
        var assurance = new ZitadelAssurance(mfa, maxAge, wantAcr is null ? null : [wantAcr]);
        Assert.Equal(met, assurance.Met(acr, amr is null ? [] : [amr], authTime is { } at ? DateTimeOffset.FromUnixTimeSeconds(at) : null,
            DateTimeOffset.FromUnixTimeSeconds(100), TimeSpan.Zero, ["mfa"]));
    }

    [Fact]
    public void WritesTheSharedNames()
    {
        var sealer = new ZitadelSealer([ZitadelSecret.From(new string('a', 32))]);
        var cookies = new AttemptCookie(sealer, new ZitadelFixedClock());
        var header = cookies.Write([new LoginAttempt
        {
            State = "s", Nonce = "n", Verifier = "v", ReturnTo = "/", CreatedAt = new ZitadelFixedClock().Now().ToUnixTimeSeconds(),
            Assurance = new(true, 300, ["a"]),
        }]);
        var pair = header.Split(';')[0];
        Assert.Contains("\"assurance\":{\"mfa\":true,\"maxAgeSeconds\":300,\"acrValues\":[\"a\"]}",
            sealer.Open("attempt", pair[(pair.IndexOf('=') + 1)..]), StringComparison.Ordinal);
    }

    [Fact]
    public void ReadsWhatItWrote()
    {
        var sealer = new ZitadelSealer([ZitadelSecret.From(new string('a', 32))]);
        var cookies = new AttemptCookie(sealer, new ZitadelFixedClock());
        var header = cookies.Write([new LoginAttempt
        {
            State = "s", Nonce = "n", Verifier = "v", ReturnTo = "/", CreatedAt = new ZitadelFixedClock().Now().ToUnixTimeSeconds(),
            Assurance = new(true, 300, ["a"]),
        }]);
        var pair = header.Split(';')[0];
        var back = cookies.Read(Support.Get("/", ("cookie", pair))).Single().Assurance!;
        Assert.Equal((true, 300, "a"), (back.Mfa, back.MaxAgeSeconds, back.Acr!.Single()));
    }

    [Theory]
    [InlineData("dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk", "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM")]
    [InlineData("aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", "ZtNPunH49FD35FWYhT5Tv8I7vRKQJ8uxMaL0_9eHjNA")]
    [InlineData("0123456789-._~ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefgh", "i_caBufRJjOkDKFmp-Kjis2bTbI-Qv4ZqkKLiIwoPp8")]
    public async Task GivesTheChallengeOfVerifier(string verifier, string challenge)
    {
        Assert.Equal(challenge, ZitadelPkceStep.Challenge(verifier));
        if (!Base64Url.TryDecode(verifier, out var bytes) || Base64Url.Encode(bytes) != verifier) return;
        var request = await new ZitadelPkceStep(new ZitadelFixedRandom(bytes)).PrepareAsync(Request, TestContext.Current.CancellationToken);
        Assert.Equal(challenge, Param(request, "code_challenge"));
    }
}
