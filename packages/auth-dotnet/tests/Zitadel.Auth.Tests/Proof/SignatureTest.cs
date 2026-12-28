using System.Numerics;
using System.Security.Cryptography;
using System.Text;
using static Zitadel.Auth.Tests.Support;

namespace Zitadel.Auth.Tests;

public class SignatureTest
{
    private const long Start = 1_767_225_600;
    private const string Orders = "https://api.example.com/orders?a=1";

    private static readonly IZitadelSigner Signer = ZitadelFakes.Signer("k1");

    private static ZitadelClaims Claims(System.Text.Json.Nodes.JsonObject? claims = null) => new((claims ?? []).Element());

    private static async Task<HttpRequestMessage> ProveAsync(string? body = "{}", HttpMethod? method = null, string url = Orders,
        HttpContent? content = null)
    {
        var request = new HttpRequestMessage(method ?? HttpMethod.Post, url)
        {
            Content = content ?? (body is null ? null : new ByteArrayContent(Encoding.UTF8.GetBytes(body))),
        };
        await new ZitadelHttpSignatureSender(Signer, clock: Vectors.Clock(Start)).ProveAsync(request, ZitadelAccessToken.From("access"), null);
        return request;
    }

    // The same headers on another method, address or body.
    private static HttpRequestMessage Copy(HttpRequestMessage from, HttpMethod? method = null, string? url = null, string? body = "{}")
    {
        var request = new HttpRequestMessage(method ?? from.Method, url ?? from.RequestUri!.AbsoluteUri)
        {
            Content = body is null ? null : new ByteArrayContent(Encoding.UTF8.GetBytes(body)),
        };
        foreach (var header in from.Headers.NonValidated) request.Headers.TryAddWithoutValidation(header.Key, header.Value);
        if (request.Content is not null && from.Content is not null)
            foreach (var header in from.Content.Headers.NonValidated) request.Content.Headers.TryAddWithoutValidation(header.Key, header.Value);
        return request;
    }

    private static string Header(HttpRequestMessage request, string name) => Messages.Header(request, name)!;

    private static void Set(HttpRequestMessage request, string name, string value) => Messages.SetHeader(request, name, value);

    private static ZitadelHttpSignatureChecker Checker(IZitadelClock? clock = null, ZitadelReplayGuard? replay = null,
        bool replayProtection = true) =>
        new([Signer.PublicKey()], clock ?? Vectors.Clock(Start), replay: replay, replayProtection: replayProtection);

    private static Task CheckAsync(ZitadelHttpSignatureChecker checker, HttpRequestMessage request) => checker.CheckAsync(request, Claims());

    private static Task<ZitadelAuthException> RefusedAsync(string code, ZitadelHttpSignatureChecker checker, HttpRequestMessage request) =>
        CodeAsync(code, () => CheckAsync(checker, request));

    public class ABoundTokenNeedsTheKeyOfTheSignature
    {
        [Fact]
        public async Task AcceptsABoundTokenOnlyFromTheKeyThatItIsBoundTo()
        {
            var checker = Checker();
            var jkt = ZitadelThumbprint.Of(Signer.PublicKey());
            Assert.True(checker.BindsKey);
            await checker.CheckAsync(await ProveAsync(), Claims(new() { ["cnf"] = new System.Text.Json.Nodes.JsonObject { ["jkt"] = jkt } }));
            foreach (var (name, value) in new[] { ("jkt", "another"), ("x5t#S256", jkt), ("", "") })
            {
                var cnf = new System.Text.Json.Nodes.JsonObject();
                if (name.Length > 0) cnf[name] = value;
                var request = await ProveAsync();
                await CodeAsync("proof_invalid", () => checker.CheckAsync(request, Claims(new() { ["cnf"] = cnf })));
            }
        }
    }

    public class AReplayAtTheLastMomentIsRefused
    {
        [Fact]
        public async Task RemembersASignatureUntilAfterTheEndOfItsWindow()
        {
            var clock = Vectors.Clock(Start - 60);
            var checker = Checker(clock);
            var request = await ProveAsync();
            await CheckAsync(checker, request);
            clock.Advance(TimeSpan.FromSeconds(120));
            await RefusedAsync("proof_repeated", checker, request);
        }
    }

    public class ASecondFormOfTheSignatureIsStillAReplay
    {
        // ECDSA accepts (r, s) and (r, n - s) for the same signed data.
        private static string SecondForm(string header)
        {
            var order = BigInteger.Parse("0ffffffff00000000ffffffffffffffffbce6faada7179e84f3b9cac2fc632551",
                System.Globalization.NumberStyles.HexNumber, System.Globalization.CultureInfo.InvariantCulture);
            var bytes = Convert.FromBase64String(header[6..^1]);
            var other = (order - new BigInteger(bytes.AsSpan(32), isUnsigned: true, isBigEndian: true))
                .ToByteArray(isUnsigned: true, isBigEndian: true);
            var half = new byte[32];
            other.CopyTo(half, 32 - other.Length);
            return $"sig1=:{Convert.ToBase64String([.. bytes[..32], .. half])}:";
        }

        [Fact]
        public async Task RefusesAUsedRequestThatHasTheSecondFormOfItsSignature()
        {
            var checker = Checker(replay: new ZitadelReplayGuard(new ZitadelMemoryCache()));
            var request = await ProveAsync();
            var again = Copy(request);
            Set(again, "signature", SecondForm(Header(request, "signature")));
            Assert.NotEqual(Header(request, "signature"), Header(again, "signature"));
            await CheckAsync(checker, request);
            await RefusedAsync("proof_repeated", checker, again);
        }
    }

    public class AnEmptyBodyHasADigest
    {
        [Theory]
        [InlineData("POST")]
        [InlineData("PUT")]
        [InlineData("PATCH")]
        public async Task SignsTheDigestOfAnEmptyBody(string method)
        {
            var request = await ProveAsync(null, new HttpMethod(method));
            Assert.Contains("\"content-digest\"", Header(request, "signature-input"), StringComparison.Ordinal);
            await CheckAsync(Checker(), request);
        }

        [Fact]
        public async Task RefusesABodyThatWasAddedToASignedRequest()
        {
            var signed = await ProveAsync(null, HttpMethod.Get);
            await RefusedAsync("proof_invalid", Checker(), Copy(signed, HttpMethod.Post, body: "x"));
        }

        [Theory]
        [InlineData(null)]
        [InlineData("")]
        public async Task RefusesASignedRequestWhoseBodyWasRemoved(string? body)
        {
            var signed = await ProveAsync("""{"amount":1}""");
            await RefusedAsync("proof_invalid", Checker(), Copy(signed, body: body));
        }

        [Fact]
        public async Task RefusesAMultipartBody()
        {
            var form = new MultipartFormDataContent { { new StringContent("1"), "a" } };
            await RefusedAsync("proof_invalid", Checker(), await ProveAsync(content: form));
        }
    }

    public class ReplayProtectionIsOnByDefault
    {
        [Fact]
        public async Task RefusesARepeatedRequestWithoutAConfiguredReplayGuard()
        {
            var checker = Checker();
            var request = await ProveAsync();
            await CheckAsync(checker, request);
            await RefusedAsync("proof_repeated", checker, request);
        }

        [Fact]
        public async Task AcceptsARepeatedRequestWhenTheReplayCheckIsOff()
        {
            var checker = Checker(replayProtection: false);
            var request = await ProveAsync();
            await CheckAsync(checker, request);
            await CheckAsync(checker, request);
        }

        [Fact]
        public async Task AcceptsTwoEqualRequestsOfTheSameSecond()
        {
            var checker = Checker();
            await CheckAsync(checker, await ProveAsync());
            await CheckAsync(checker, await ProveAsync());
        }
    }

    public class Signature
    {
        [Fact]
        public async Task AcceptsASignedRequestAndLeavesItsBodyReadable()
        {
            var request = await ProveAsync();
            await CheckAsync(Checker(), request);
            Assert.Equal("{}", await request.Content!.ReadAsStringAsync());
        }

        [Fact]
        public async Task AcceptsARequestWithoutABody() => await CheckAsync(Checker(), await ProveAsync(null, HttpMethod.Get));

        [Theory]
        [InlineData("another body")]
        [InlineData("another method")]
        [InlineData("another address")]
        [InlineData("another token")]
        [InlineData("no signature")]
        public async Task Refuses(string change)
        {
            var signed = await ProveAsync();
            var request = change switch
            {
                "another body" => Copy(signed, body: "[]"),
                "another method" => Copy(signed, HttpMethod.Put),
                "another address" => Copy(signed, url: "https://api.example.com/other?a=1"),
                _ => Copy(signed),
            };
            if (change == "another token") Set(request, "authorization", "Bearer other");
            if (change == "no signature") request.Headers.Remove("signature-input");
            await RefusedAsync("proof_invalid", Checker(), request);
        }

        [Fact]
        public async Task RefusesAnOldSignature() =>
            await RefusedAsync("proof_invalid", Checker(Vectors.Clock(Start + 100)), await ProveAsync());

        [Fact]
        public async Task RefusesASignatureThatWasUsedBefore()
        {
            var checker = Checker(replay: new ZitadelReplayGuard(new ZitadelMemoryCache()));
            var request = await ProveAsync();
            await CheckAsync(checker, request);
            await RefusedAsync("proof_repeated", checker, request);
        }

        [Fact]
        public async Task RefusesABodyOver1MiB() =>
            await CodeAsync("proof_invalid", () => ProveAsync(new string('x', (1 << 20) + 1)));

        private sealed class Once(byte[] data) : MemoryStream(data)
        {
            public override bool CanSeek => false;
        }

        [Fact]
        public async Task RefusesABodyThatWasReadBeforeTheCheck()
        {
            var request = Copy(await ProveAsync(), body: null);
            request.Content = new StreamContent(new Once(Encoding.UTF8.GetBytes("{}")));
            await request.Content.CopyToAsync(Stream.Null);
            await RefusedAsync("proof_invalid", Checker(), request);
        }

        [Fact]
        public void NeedsAKey() => Field("keys", () => new ZitadelHttpSignatureChecker([]));

        private static async Task<HttpRequestMessage> SignedWithAsync(IReadOnlyList<string> names, params (string Name, string Value)[] headers)
        {
            var request = await ProveAsync();
            foreach (var (name, value) in headers) Set(request, name, value);
            var parameters = Header(request, "signature-input")[5..].Replace(")", $"{string.Concat(names.Select(n => $" \"{n}\""))})", StringComparison.Ordinal);
            var url = request.RequestUri!;
            var lines = parameters[1..parameters.IndexOf(')')].Split(' ').Select(quoted =>
            {
                var name = quoted.Trim('"');
                var value = name switch
                {
                    "@method" => request.Method.Method,
                    "@authority" => url.Authority,
                    "@path" => url.AbsolutePath,
                    "@query" => url.Query,
                    _ => Header(request, name),
                };
                return $"{quoted}: {value}\n";
            });
            var data = Encoding.UTF8.GetBytes($"{string.Concat(lines)}\"@signature-params\": {parameters}");
            Set(request, "signature-input", $"sig1={parameters}");
            Set(request, "signature", $"sig1=:{Convert.ToBase64String(await Signer.SignAsync(data))}:");
            return request;
        }

        private static string[] Filler(int count) => [.. Enumerable.Range(0, count).Select(i => $"x-{i}")];

        private static (string, string)[] Filled => [.. Filler(40).Select(n => (n, "1"))];

        [Fact]
        public async Task Accepts32CoveredNames() => await CheckAsync(Checker(), await SignedWithAsync(Filler(26), Filled));

        [Theory]
        [InlineData("a name twice")]
        [InlineData("a name twice in another case")]
        [InlineData("33 names")]
        [InlineData("more than 64 KiB")]
        public async Task RefusesASignatureOver(string what)
        {
            var request = what switch
            {
                "a name twice" => await SignedWithAsync(["@method"]),
                "a name twice in another case" => await SignedWithAsync(["Content-Digest"]),
                "33 names" => await SignedWithAsync(Filler(27), Filled),
                _ => await SignedWithAsync(["x-big"], ("x-big", new string('a', 65_536))),
            };
            await RefusedAsync("proof_invalid", Checker(), request);
        }

        [Fact]
        public async Task DoesNotSignMoreThan64KiB() => await CodeAsync("credential_failed",
            () => ProveAsync(null, HttpMethod.Get, $"https://api.example.com/{new string('a', 65_000)}{new string('b', 600)}"));

        [Fact]
        public async Task SignsAConfiguredAddressWithoutItsDefaultPort()
        {
            var moved = Copy(await ProveAsync(), url: "http://internal:8080/orders?a=1");
            var (_, refusal) = await Binding.CheckAsync(moved, "https://api.example.com:443", "Bearer", Claims(), [Checker()], default);
            Assert.Null(refusal);
        }
    }

    public class SignatureVectors
    {
        public static TheoryData<int, string> Cases => Vectors.Rows("http_signature", "cases");

        [Theory, MemberData(nameof(Cases))]
        public async Task RunsTheCase(int index, string name)
        {
            var file = Vectors.Load("http_signature");
            var one = file["cases"]![index]!;
            var keys = file["jwks"]!["keys"]!.AsArray().Select(k => new ZitadelPublicKey(k!.DeepClone().AsObject(), k["alg"].Text(),
                ZitadelKeyId.From(k["kid"].Text()))).ToList();
            var clock = Vectors.Clock(file["now"]!.GetValue<long>());
            var checker = new ZitadelHttpSignatureChecker(keys, clock, TimeSpan.FromSeconds(file["maxAgeSeconds"]!.GetValue<int>()));
            var request = new HttpRequestMessage(new HttpMethod(one["method"].Text()), one["url"].Text());
            if (one["body"]?.GetValue<string>() is { Length: > 0 } body) request.Content = new ByteArrayContent(System.Text.Encoding.UTF8.GetBytes(body));
            foreach (var (header, value) in one["headers"]!.AsObject())
                if (!request.Headers.TryAddWithoutValidation(header, value.Text()))
                    (request.Content ??= new ByteArrayContent([])).Headers.TryAddWithoutValidation(header, value.Text());
            var passed = true;
            try { await checker.CheckAsync(request, new ZitadelClaims(new System.Text.Json.Nodes.JsonObject().Element()), TestContext.Current.CancellationToken); }
            catch (ZitadelAuthException) { passed = false; }
            Assert.True(one["valid"]!.GetValue<bool>() == passed, name);
            if (passed && request.Headers.TryGetValues("signature", out var signed))
            {
                // The padding of the signature is optional.
                var unpadded = System.Text.RegularExpressions.Regex.Replace(signed.Single(), "=+:$", ":");
                request.Headers.Remove("signature");
                request.Headers.TryAddWithoutValidation("signature", unpadded);
                var again = new ZitadelHttpSignatureChecker(keys, clock, TimeSpan.FromSeconds(file["maxAgeSeconds"]!.GetValue<int>()));
                await again.CheckAsync(request, new ZitadelClaims(new System.Text.Json.Nodes.JsonObject().Element()), TestContext.Current.CancellationToken);
            }
            Ran.Case("http_signature", "cases", index);
        }
    }
}
