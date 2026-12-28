using System.Text.Json.Nodes;
using static Zitadel.Auth.Tests.Support;

namespace Zitadel.Auth.Tests;

public class VerifierTest
{
    private static JsonObject Active(ZitadelFakeIssuer issuer) => new()
    {
        ["active"] = true,
        ["iss"] = issuer.Issuer,
        ["aud"] = issuer.ClientId,
        ["sub"] = "u",
        ["amr"] = new JsonArray("pwd"),
        ["exp"] = issuer.Clock.Now().ToUnixTimeSeconds() + 600,
    };

    private static (ZitadelFakeIssuer, ZitadelAuth, ZitadelExpectation) Setup()
    {
        var issuer = new ZitadelFakeIssuer();
        return (issuer, new ZitadelAuth(issuer.Config(), issuer.Options()),
            new(ZitadelIssuer.From(issuer.Issuer), [ZitadelAudience.From(issuer.ClientId)]));
    }

    private static async Task RefusesAsync(Func<ZitadelFakeIssuer, JsonObject> answer)
    {
        var (issuer, auth, want) = Setup();
        issuer.Answers["/introspect"] = () => Stub.Json(answer(issuer).ToJsonString());
        await CodeAsync("token_invalid", () => new ZitadelRemoteVerifier(auth.TokenClient).VerifyAsync(ZitadelAccessToken.From("opaque"), want));
    }

    public class IntrospectionNeedsExpiryIssuerAndStart
    {
        [Fact]
        public async Task RefusesATokenWithoutExp() => await RefusesAsync(issuer =>
        {
            var answer = Active(issuer);
            answer.Remove("exp");
            return answer;
        });

        [Fact]
        public async Task RefusesATokenThatIsNotValidYet() => await RefusesAsync(issuer =>
        {
            var answer = Active(issuer);
            answer["nbf"] = 4_000_000_000;
            return answer;
        });

        [Fact]
        public async Task RefusesARefreshTokenThatIntrospectionCallsActive() => await RefusesAsync(issuer =>
        {
            var answer = Active(issuer);
            answer["token_type"] = "refresh_token";
            return answer;
        });

        [Fact]
        public async Task RefusesATokenWithoutAnIssuer() => await RefusesAsync(issuer =>
        {
            var answer = Active(issuer);
            answer.Remove("iss");
            return answer;
        });
    }

    public class IntrospectionRefusesInactive
    {
        [Fact]
        public async Task KeepsAPositiveAnswerForTheGivenTime()
        {
            var (issuer, auth, want) = Setup();
            issuer.Answers["/introspect"] = () => Stub.Json(Active(issuer).ToJsonString());
            var verifier = new ZitadelRemoteVerifier(auth.TokenClient, cacheFor: TimeSpan.FromSeconds(30));
            var token = ZitadelAccessToken.From("opaque");
            await verifier.VerifyAsync(token, want);
            await verifier.VerifyAsync(token, want);
            Assert.Single(issuer.Requests, one => one.Url.AbsolutePath == "/introspect");
        }

        [Fact]
        public async Task RefusesAnInactiveToken()
        {
            var (issuer, auth, want) = Setup();
            issuer.Answers["/introspect"] = () => Stub.Json("""{"active":false}""");
            await CodeAsync("token_invalid", () => auth.TokenVerifier.VerifyAsync(ZitadelAccessToken.From("o"), want));
        }
    }

    public class JWTVectors
    {
        public static TheoryData<int, string> Cases => Vectors.Rows("jwt", "cases");

        [Theory, MemberData(nameof(Cases))]
        public async Task RunsTheCase(int index, string name)
        {
            var file = Vectors.Load("jwt");
            var one = file["cases"]![index]!;
            var clock = Vectors.Clock(file["now"]!.GetValue<long>());
            var services = new ZitadelServices(new Stub(_ => Task.FromResult(Stub.Json(file["jwks"]!.ToJsonString()))), clock);
            var set = new ZitadelKeySet($"{file["issuer"].Text()}/keys", services);
            var verifier = new ZitadelLocalVerifier(_ => Task.FromResult(set), new ZitadelV4Dialect(), clock: clock);
            string? code = null;
            try
            {
                await verifier.VerifyAsync(ZitadelAccessToken.From(one["token"].Text()),
                    new(ZitadelIssuer.From(file["issuer"].Text()), [ZitadelAudience.From(file["audience"].Text())]),
                    TestContext.Current.CancellationToken);
            }
            catch (ZitadelAuthException error) { code = error.Code; }
            Assert.True(one["error"]?.GetValue<string>() == code, $"{name}: {code}");
            Ran.Case("jwt", "cases", index);
        }
    }
}
