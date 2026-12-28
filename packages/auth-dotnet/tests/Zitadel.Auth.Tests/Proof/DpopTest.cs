using System.Security.Cryptography;
using System.Text.Json.Nodes;
using static Zitadel.Auth.Tests.Support;

namespace Zitadel.Auth.Tests;

public class DpopTest
{
    private const long Start = 1_700_000_000;
    private const string Orders = "https://api.example.com/orders";

    // One key for the class, so that the claims of one test fit its proofs.
    private static readonly Ed25519KeySigner Signer = new();
    private static readonly string Thumbprint = ZitadelThumbprint.Of(Signer.PublicKey());

    private static ZitadelClaims Claims(JsonNode? cnf) => new(new JsonObject { ["cnf"] = cnf }.Element());

    private static ZitadelClaims Bound => Claims(new JsonObject { ["jkt"] = Thumbprint });

    private static ZitadelDPoPChecker Checker(IZitadelClock? clock = null, IReadOnlyList<IZitadelAlgorithm>? algorithms = null,
        ZitadelSealer? nonce = null, bool allowBearer = false) =>
        new(new ZitadelReplayGuard(new ZitadelMemoryCache(clock: clock)), algorithms ?? [.. ZitadelStandardAlgorithms.All, new Ed25519Algorithm()],
            nonce: nonce, allowBearer: allowBearer, clock: clock);

    // A fresh request with a valid proof of the key of this class.
    private static async Task<HttpRequestMessage> ProvenAsync(IZitadelClock? clock = null, string? nonce = null)
    {
        var request = new HttpRequestMessage(HttpMethod.Get, Orders);
        await new ZitadelDPoPSender(Signer, clock).ProveAsync(request, ZitadelAccessToken.From("at"), nonce);
        return request;
    }

    private static async Task<ZitadelAuthException> RefusalAsync(Task check) => await Assert.ThrowsAsync<ZitadelAuthException>(() => check);

    private static string Header(HttpRequestMessage request, string name) => request.Headers.NonValidated[name].ToString();

    private static JsonObject Part(string jwt, int index) =>
        JsonNode.Parse(System.Buffers.Text.Base64Url.DecodeFromChars(jwt.Split('.')[index]))!.AsObject();

    public class DPoPVectors
    {
        public static TheoryData<int, string> Cases => Vectors.Rows("dpop", "cases");

        private static HttpRequestMessage Incoming(string method, string url, string? token, string? proof)
        {
            var request = new HttpRequestMessage(new HttpMethod(method), url);
            if (!string.IsNullOrEmpty(token)) request.Headers.TryAddWithoutValidation("authorization", $"DPoP {token}");
            if (!string.IsNullOrEmpty(proof)) request.Headers.TryAddWithoutValidation("dpop", proof);
            return request;
        }

        [Theory, MemberData(nameof(Cases))]
        public async Task RunsTheCase(int index, string name)
        {
            var file = Vectors.Load("dpop");
            var one = file["cases"]![index]!;
            var clock = Vectors.Clock(one["now"]!.GetValue<long>());
            var checker = new ZitadelDPoPChecker(new ZitadelReplayGuard(new ZitadelMemoryCache(clock: clock)),
                algorithms: [.. ZitadelStandardAlgorithms.All, new Ed25519Algorithm()],
                window: TimeSpan.FromSeconds(file["window"]!.GetValue<int>()), clock: clock);
            var claims = new ZitadelClaims(new JsonObject { ["cnf"] = new JsonObject { ["jkt"] = one["jkt"]?.DeepClone() } }.Element());
            var result = "ok";
            try
            {
                await checker.CheckAsync(Incoming(one["method"].Text(), one["url"].Text(), one["token"]?.GetValue<string>(), one["proof"]?.GetValue<string>()),
                    claims, TestContext.Current.CancellationToken);
            }
            catch (ZitadelAuthException error) { result = error.ServerError ?? error.Code; }
            Assert.True(one["result"].Text() == result, $"{name}: {result}");
            Ran.Case("dpop", "cases", index);
        }
    }

    public class DPoPSender
    {
        private static readonly ZitadelFixedClock Clock = Vectors.Clock(Start);

        [Fact]
        public void NamesItsKeyAndAlgorithm()
        {
            var sender = new ZitadelDPoPSender(Signer, Clock);
            Assert.Equal((Thumbprint, "EdDSA"), (sender.Thumbprint, sender.Algorithm));
        }

        [Fact]
        public async Task SignsTheMethodTheAddressTheTokenAndTheNonce()
        {
            var sender = new ZitadelDPoPSender(Signer, Clock);
            var file = Vectors.Load("dpop");
            var request = new HttpRequestMessage(HttpMethod.Post, "https://API.example.com:443/orders?page=1#x");
            var token = file["token"].Text();
            await sender.ProveAsync(request, ZitadelAccessToken.From(token), "n-1");
            Assert.Equal($"DPoP {token}", Header(request, "authorization"));
            var proof = Header(request, "dpop");
            var header = Part(proof, 0);
            Assert.Equal(("dpop+jwt", "OKP"), (header["typ"].Text(), header["jwk"]!["kty"].Text()));
            Assert.False(header["jwk"]!.AsObject().ContainsKey("d"));
            var claims = Part(proof, 1);
            Assert.Equal(("POST", Orders, "n-1"), (claims["htm"].Text(), claims["htu"].Text(), claims["nonce"].Text()));
            Assert.Equal(Start, claims["iat"]!.GetValue<long>());
            Assert.Equal(file["ath"].Text(), claims["ath"].Text());
            // A token request has no token, and each proof has its own ID.
            var again = new HttpRequestMessage(HttpMethod.Post, Orders);
            await sender.ProveAsync(again, null, null);
            var next = Part(Header(again, "dpop"), 1);
            Assert.False(again.Headers.Contains("authorization"));
            Assert.False(next.ContainsKey("ath"));
            Assert.False(next.ContainsKey("nonce"));
            Assert.NotEqual(claims["jti"].Text(), next["jti"].Text());
        }

        [Fact]
        public async Task KeepsTheContractOfAProofSender()
        {
            foreach (var one in ZitadelContracts.ProofSender(() => new ZitadelDPoPSender(Signer))) await one.RunAsync();
        }
    }

    public class DPoPTargets
    {
        private static async Task<string> TargetAsync(string address)
        {
            var request = new HttpRequestMessage(HttpMethod.Get, address);
            await new ZitadelDPoPSender(Signer).ProveAsync(request, null, null);
            return Part(Header(request, "dpop"), 1)["htu"].Text();
        }

        public static TheoryData<int, string> Cases => Vectors.Rows("dpop", "targets");

        [Theory, MemberData(nameof(Cases))]
        public async Task WritesTheAddress(int index, string name)
        {
            var one = Vectors.List("dpop", "targets")[index]!;
            Assert.True(one["htu"].Text() == await TargetAsync(one["address"].Text()), name);
            Ran.Case("dpop", "targets", index);
        }

        [Theory]
        [InlineData("https://a.example/%24%26%2B%3A%3D%40", "https://a.example/$&+:=@")]
        [InlineData("https://a.example/!*'();,", "https://a.example/%21%2A%27%28%29%3B%2C")]
        [InlineData("https://a.example/%ff%c3%A9", "https://a.example/%FF%C3%A9")]
        public async Task EscapesThePathAsTheOtherLibrariesDo(string address, string htu) =>
            Assert.Equal(htu, await TargetAsync(address));
    }

    public class DPoPCheckerContract
    {
        [Fact]
        public async Task KeepsTheContractOfAProofChecker()
        {
            foreach (var one in ZitadelContracts.ProofChecker(() => Checker(), Bound, () => ProvenAsync())) await one.RunAsync();
        }
    }

    public class AProofWorksOnce
    {
        [Fact]
        public async Task KeepsAProofUsedForAsLongAsItIsFreshAndNoLongerRefusedOnes()
        {
            var clock = Vectors.Clock(Start);
            // The client is ahead by the whole window, so the proof stays fresh for two.
            var request = await ProvenAsync(Vectors.Clock(Start + 300));
            var checker = Checker(clock);
            var other = new HttpRequestMessage(HttpMethod.Put, Orders);
            foreach (var header in request.Headers.NonValidated) other.Headers.TryAddWithoutValidation(header.Key, header.Value);
            await RefusalAsync(checker.CheckAsync(other, Bound));
            await checker.CheckAsync(request, Bound);
            foreach (var later in new[] { 0, 600 })
            {
                clock.Advance(TimeSpan.FromSeconds(later));
                var error = await RefusalAsync(checker.CheckAsync(request, Bound));
                Assert.Equal(("proof_repeated", "invalid_dpop_proof"), (error.Code, error.ServerError));
            }
        }

        private sealed class Down : IZitadelCache
        {
            public ValueTask<string?> GetAsync(string key, CancellationToken cancellationToken = default) => new((string?)null);
            public ValueTask PutAsync(string key, string value, TimeSpan life, CancellationToken cancellationToken = default) => default;
            public ValueTask<bool> AddIfAbsentAsync(string key, TimeSpan life, CancellationToken cancellationToken = default) =>
                throw new InvalidOperationException("down");
        }

        [Fact]
        public async Task FailsClosedWithACacheThatFails()
        {
            var checker = new ZitadelDPoPChecker(new ZitadelReplayGuard(new Down()), [new Ed25519Algorithm()]);
            var error = await RefusalAsync(checker.CheckAsync(await ProvenAsync(), Bound));
            Assert.Equal("store_unavailable", error.Code);
        }
    }

    public class DPoPNonce
    {
        [Fact]
        public async Task AsksForItsOwnNonceAndRenewsItAfterHalfAWindow()
        {
            var clock = Vectors.Clock(Start);
            var sealer = new ZitadelSealer([ZitadelSecret.From("0123456789abcdef0123456789abcdef")]);
            var checker = Checker(clock, nonce: sealer);
            async Task<IReadOnlyDictionary<string, string>> Ask(string? nonce = null) =>
                await checker.CheckAsync(await ProvenAsync(clock, nonce), Bound);
            static string NonceOf(ZitadelAuthException error) =>
                ((IReadOnlyDictionary<string, string>)error.Data["zitadel.headers"]!)["dpop-nonce"];
            var first = await RefusalAsync(Ask());
            Assert.Equal("use_dpop_nonce", first.ServerError);
            var fresh = NonceOf(first);
            Assert.Equal("1700000000", sealer.Open("dpop-nonce", fresh));
            Assert.False((await Ask(fresh)).ContainsKey("dpop-nonce"));
            Assert.Equal("use_dpop_nonce", (await RefusalAsync(Ask("forged"))).ServerError);
            clock.Advance(TimeSpan.FromSeconds(180));
            Assert.True((await Ask(fresh)).ContainsKey("dpop-nonce"));
            clock.Advance(TimeSpan.FromSeconds(180));
            var expired = await RefusalAsync(Ask(fresh));
            Assert.Equal("use_dpop_nonce", expired.ServerError);
            Assert.NotEmpty(NonceOf(expired));
        }
    }

    public class AProofNeedsOneTokenOfTheDPoPScheme
    {
        [Theory]
        [InlineData("two proofs")]
        [InlineData("bearer")]
        [InlineData("no token")]
        [InlineData("two tokens")]
        public async Task Refuses(string change)
        {
            var request = await ProvenAsync();
            switch (change)
            {
                case "two proofs": request.Headers.TryAddWithoutValidation("dpop", Header(request, "dpop")); break;
                case "bearer":
                    request.Headers.Remove("authorization");
                    request.Headers.TryAddWithoutValidation("authorization", "Bearer at");
                    break;
                case "no token": request.Headers.Remove("authorization"); break;
                default: request.Headers.TryAddWithoutValidation("authorization", "DPoP at"); break;
            }
            await RefusalAsync(Checker().CheckAsync(request, Bound));
        }

        [Fact]
        public async Task RefusesACnfClaimThatIsNoObject() =>
            await RefusalAsync(Checker().CheckAsync(await ProvenAsync(), Claims("x")));

        [Theory]
        [InlineData("Bearer a", "Bearer", "a", false)]
        [InlineData("dpop a", "DPoP", "a", false)]
        [InlineData("DPoP  a", "DPoP", "a", false)]
        [InlineData("Basic a", "", null, false)]
        [InlineData("DPoP", "DPoP", null, true)]
        [InlineData("DPoP a, b", "DPoP", null, true)]
        [InlineData("Basic a, Bearer b", "Bearer", null, true)]
        public void ReadsTheTokenOf(string authorization, string scheme, string? token, bool invalid) =>
            Assert.Equal(new SentToken(scheme, token, invalid), Binding.ReadToken(Get("https://a.example/", ("authorization", authorization))));

        private sealed class Seeing : IZitadelProofChecker
        {
            public string? Url { get; private set; }
            public string? Body { get; private set; }
            public bool BindsKey => false;
            public async Task<IReadOnlyDictionary<string, string>> CheckAsync(HttpRequestMessage request, ZitadelClaims claims,
                CancellationToken cancellationToken = default)
            {
                Url = request.RequestUri!.AbsoluteUri;
                Body = await request.Content!.ReadAsStringAsync(cancellationToken);
                return new Dictionary<string, string>();
            }
        }

        [Fact]
        public async Task GivesACheckerThePublicAddressAndLeavesTheBodyOfTheRequest()
        {
            var request = new HttpRequestMessage(HttpMethod.Post, "http://10.0.0.1:8080/a%2Fb?c=1") { Content = new StringContent("x") };
            var seen = new Seeing();
            await Binding.CheckAsync(request, "https://api.example.com/base", "Bearer", new ZitadelClaims(new JsonObject().Element()), [seen], default);
            Assert.Equal(("https://api.example.com/a%2Fb?c=1", "x"), (seen.Url, seen.Body));
            Assert.Equal("x", await request.Content.ReadAsStringAsync());
        }

        [Fact]
        public void OffersBearerOnlyWithoutADPoPChecker()
        {
            var challenge = new ZitadelChallenge { Error = "invalid_token" };
            var only = Assert.Single(Binding.Challenges(challenge, "DPoP", []));
            Assert.Equal((challenge with { Scheme = "Bearer" }).ToString(), only.ToString());
        }
    }

    public class DPoPConfiguration
    {
        private static ZitadelReplayGuard Replay => new(new ZitadelMemoryCache());

        private sealed class Named(string name) : IZitadelAlgorithm
        {
            public string Name => name;
            public bool Verify(ZitadelPublicKey key, byte[] data, byte[] signature) => false;
        }

        [Theory]
        [InlineData(360)]
        [InlineData(0)]
        public void RefusesAWindow(int seconds) =>
            Field("window", () => new ZitadelDPoPChecker(Replay, window: TimeSpan.FromSeconds(seconds)));

        [Theory]
        [InlineData("none")]
        [InlineData("HS256")]
        [InlineData(null)]
        public void RefusesTheAlgorithm(string? name) =>
            Field("algorithms", () => new ZitadelDPoPChecker(Replay, name is null ? [] : [new Named(name)]));

        [Fact]
        public void NeedsAReplayGuard() => Field("replayGuard", () => new ZitadelDPoPChecker(null!));

        [Fact]
        public async Task AcceptsOnlyItsAlgorithms()
        {
            var es256 = ZitadelStandardAlgorithms.All.Where(a => a.Name == "ES256").ToList();
            var checker = Checker(algorithms: es256, allowBearer: true);
            Assert.True(checker.AllowBearer);
            Assert.True(checker.BindsKey);
            Assert.Equal(["ES256"], checker.Algorithms);
            await RefusalAsync(checker.CheckAsync(await ProvenAsync(), Bound));
        }

        [Fact]
        public void RefusesASenderKeyForRS256()
        {
            using var rsa = RSA.Create(2048);
            Field("dpop", () => new ZitadelDPoPSender(new ZitadelPemSigner(rsa.ExportPkcs8PrivateKeyPem(), "RS256")));
        }

        [Fact]
        public void RefusesASenderKeyForES384()
        {
            using var key = ECDsa.Create(ECCurve.NamedCurves.nistP384);
            Field("dpop", () => new ZitadelDPoPSender(new ZitadelPemSigner(key.ExportPkcs8PrivateKeyPem(), "ES384")));
        }

        [Fact]
        public void RefusesNoSigner() => Field("dpop", () => new ZitadelDPoPSender(null!));
    }
}
