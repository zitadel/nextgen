package com.zitadel.auth.resource;

import com.zitadel.auth.port.ZitadelQuota;
import com.zitadel.auth.port.ZitadelAddOutcome;
import static org.junit.jupiter.api.Assertions.*;

import com.zitadel.auth.TestKeys;
import com.zitadel.auth.ZitadelAuth;
import com.zitadel.auth.ZitadelAuthOptions;
import com.zitadel.auth.authorize.ZitadelAssurance;
import com.zitadel.auth.config.ZitadelAuthConfig;
import com.zitadel.auth.credential.ZitadelAccessToken;
import com.zitadel.auth.credential.ZitadelSealer;
import com.zitadel.auth.credential.ZitadelSecret;
import com.zitadel.auth.jose.ZitadelClaims;
import com.zitadel.auth.dialect.ZitadelTokenVerifier;
import com.zitadel.auth.dialect.ZitadelPrincipalKind;
import com.zitadel.auth.dialect.ZitadelV4Dialect;
import com.zitadel.auth.dialect.ZitadelV5Dialect;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import com.zitadel.auth.guard.ZitadelAllGuards;
import com.zitadel.auth.guard.ZitadelGuard;
import com.zitadel.auth.guard.ZitadelGuardResult;
import com.zitadel.auth.guard.ZitadelRefuse;
import com.zitadel.auth.guard.ZitadelProceed;
import com.zitadel.auth.guard.ZitadelRefuse;
import com.zitadel.auth.identifier.ZitadelAudience;
import com.zitadel.auth.identifier.ZitadelResourceUrl;
import com.zitadel.auth.identifier.ZitadelRole;
import com.zitadel.auth.identifier.ZitadelScope;
import com.zitadel.auth.permission.ZitadelAnswer;
import com.zitadel.auth.permission.ZitadelDecider;
import com.zitadel.auth.permission.ZitadelQuestion;
import com.zitadel.auth.port.ZitadelCache;
import com.zitadel.auth.port.ZitadelHttpRequest;
import com.zitadel.auth.port.ZitadelMemoryCache;
import com.zitadel.auth.proof.ZitadelDPoPChecker;
import com.zitadel.auth.proof.ZitadelDPoPSender;
import com.zitadel.auth.proof.ZitadelHttpSignatureChecker;
import com.zitadel.auth.proof.ZitadelHttpSignatureSender;
import com.zitadel.auth.proof.ZitadelProofChecker;
import com.zitadel.auth.proof.ZitadelReplayGuard;
import com.zitadel.auth.testkit.ZitadelFakeIssuer;
import com.zitadel.auth.testkit.ZitadelFakeUser;
import com.zitadel.auth.testkit.ZitadelFixedClock;
import java.nio.charset.StandardCharsets;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.Set;
import java.util.concurrent.atomic.AtomicInteger;
import org.junit.jupiter.api.Nested;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.params.ParameterizedTest;
import org.junit.jupiter.params.provider.CsvSource;
import org.junit.jupiter.params.provider.ValueSource;

class ResourceTest {
    private static final String ADDRESS = "https://orders.example.com";
    private static final String ORDERS = ADDRESS + "/orders";

    private final ZitadelFixedClock clock = new ZitadelFixedClock(1_800_000_000L);
    private final ZitadelFakeIssuer issuer = new ZitadelFakeIssuer("https://issuer.example.com", clock);
    private final ZitadelAuth auth = new ZitadelAuth(
            ZitadelAuthConfig.builder().issuer(issuer.issuer()).clientId("app").build(),
            ZitadelAuthOptions.builder().http(issuer).clock(clock).build());

    // Options of a resource that also takes tokens for the client of the application.
    private static final class Values {
        List<ZitadelScope> scopes;
        List<ZitadelRole> roles;
        List<ZitadelPrincipalKind> callers;
        ZitadelTokenVerifier verifier;
        List<ZitadelProofChecker> proofs;

        ZitadelProtectedResource.Options build() {
            return new ZitadelProtectedResource.Options(List.of(ZitadelAudience.of("app")), null, scopes, roles,
                    callers, verifier, proofs, false);
        }
    }

    private ZitadelProtectedResource resource(java.util.function.Consumer<Values> set) {
        var values = new Values();
        set.accept(values);
        return auth.resource(ZitadelResourceUrl.of(ADDRESS), values.build());
    }

    private ZitadelProtectedResource resource() {
        return resource(v -> {
        });
    }

    // The claims of a user token; a null value removes a claim.
    private Map<String, Object> claims(Map<String, Object> changes) {
        Map<String, Object> claims = new LinkedHashMap<>(Map.of("sub", "user-1", "sid", "s",
                "auth_time", clock.now().getEpochSecond(), "aud", "app"));
        claims.putAll(changes);
        return claims;
    }

    // Java signs the given claims over its defaults, so that a claim is removed by leaving it out.
    private String token(Map<String, Object> changes, String type) {
        var claims = claims(changes);
        claims.values().removeIf(java.util.Objects::isNull);
        return issuer.sign(claims, Map.of("typ", type));
    }

    private String token(Map<String, Object> changes) {
        return token(changes, "at+jwt");
    }

    private static Map<String, Object> without(String... names) {
        var changes = new LinkedHashMap<String, Object>();
        for (String name : names) {
            changes.put(name, null);
        }
        return changes;
    }

    private static ZitadelGuardResult call(ZitadelProtectedResource resource, String authorization, String url) {
        var request = ZitadelHttpRequest.get(url);
        if (authorization != null) {
            request = request.withHeader("authorization", authorization);
        }
        return resource.guard().decide(request);
    }

    private static ZitadelGuardResult call(ZitadelProtectedResource resource, String authorization) {
        return call(resource, authorization, ADDRESS + "/");
    }

    private static int status(ZitadelGuardResult result) {
        return result instanceof ZitadelRefuse refuse ? refuse.status() : 200;
    }

    private static String challenge(ZitadelGuardResult result) {
        return String.join(", ", ((ZitadelRefuse) result).toResponse().headerValues("www-authenticate"));
    }

    private static ZitadelProofChecker passes(boolean binds, AtomicInteger calls) {
        return new ZitadelProofChecker() {
            @Override
            public boolean bindsKey() {
                return binds;
            }

            @Override
            public Map<String, String> check(ZitadelHttpRequest request, ZitadelClaims claims) {
                calls.incrementAndGet();
                return Map.of();
            }
        };
    }

    private final Map<String, Object> bound = Map.of("cnf", Map.of("jkt", "x"));

    @Nested
    class ABoundTokenNeedsACheckOfItsKey {
        @ParameterizedTest
        @CsvSource({"false,401", "true,200"})
        void answersABoundTokenWithAChecker(boolean binds, int expected) {
            var api = resource(v -> v.proofs = List.of(passes(binds, new AtomicInteger())));
            assertEquals(expected, status(call(api, "Bearer " + token(bound))));
        }

        @ParameterizedTest
        @ValueSource(booleans = {false, true})
        void needsEveryCheckerThatBindsToAgree(boolean bindingFirst) {
            ZitadelProofChecker binding = new ZitadelProofChecker() {
                @Override
                public boolean bindsKey() {
                    return true;
                }

                @Override
                public Map<String, String> check(ZitadelHttpRequest request, ZitadelClaims claims) {
                    throw new ZitadelAuthException(ZitadelErrorCode.PROOF_INVALID);
                }
            };
            var ignores = passes(false, new AtomicInteger());
            var api = resource(v -> v.proofs = bindingFirst ? List.of(binding, ignores) : List.of(ignores, binding));
            assertEquals(401, status(call(api, "Bearer " + token(bound))));
        }
    }

    @Nested
    class ARoleNeedsAnActiveTeam {
        private ZitadelProtectedResource holding(Map<String, Object> roles, List<ZitadelRole> required) {
            return resource(v -> {
                v.verifier = (token, want) -> new ZitadelV4Dialect().principal(new ZitadelClaims(Map.of(
                        "sub", "u", "sid", "s", "auth_time", clock.now().getEpochSecond(), "aud", "app",
                        "urn:zitadel:iam:user:resourceowner:id", "t", "urn:zitadel:iam:org:project:roles", roles)), token);
                v.roles = required;
            });
        }

        @Test
        void needsEveryRoleOfTheListInTheActiveTeam() {
            var required = List.of(ZitadelRole.of("admin"), ZitadelRole.of("editor"));
            var onlyAdmin = holding(Map.of("admin", Map.of("t", Map.of())), required);
            assertEquals(403, status(call(onlyAdmin, "Bearer t")));
            var split = holding(Map.of("admin", Map.of("t", Map.of()), "editor", Map.of("other", Map.of())), required);
            assertEquals(403, status(call(split, "Bearer t")));
            var both = holding(Map.of("admin", Map.of("t", Map.of()), "editor", Map.of("t", Map.of())), required);
            assertEquals(200, status(call(both, "Bearer t")));
        }

        @Test
        void refusesARoleOfACallerWithoutAnActiveTeam() {
            var api = resource(v -> {
                v.verifier = (token, want) -> new ZitadelV5Dialect()
                        .principal(new ZitadelClaims(Map.of("sub", "u", "sid", "s", "roles", List.of("admin"))), token);
                v.roles = List.of(ZitadelRole.of("admin"));
            });
            assertEquals(403, status(call(api, "Bearer t")));
        }

        @Test
        void needsARoleInTheOwnTeamAndAUser() {
            var api = resource(v -> v.roles = List.of(ZitadelRole.of("r")));
            assertEquals(403, status(call(api, "Bearer " + token(Map.of()))));
            var service = without("auth_time", "sid");
            service.put("sub", "s");
            service.put("client_id", "s");
            assertEquals(403, status(call(api, "Bearer " + token(service))));
        }
    }

    @Nested
    class ACustomDeciderAnswersTheRolesAndScopesOfAnApi {
        private ZitadelProtectedResource api(ZitadelDecider decider, java.util.function.Consumer<Values> set) {
            var deciding = new ZitadelAuth(ZitadelAuthConfig.builder().issuer(issuer.issuer()).clientId("app").build(),
                    ZitadelAuthOptions.builder().http(issuer).clock(clock).decider(decider).build());
            var values = new Values();
            values.verifier = (token, want) -> new ZitadelV4Dialect().principal(new ZitadelClaims(Map.of(
                    "sub", "u", "sid", "s", "auth_time", clock.now().getEpochSecond(), "aud", "app",
                    "urn:zitadel:iam:user:resourceowner:id", "t",
                    "urn:zitadel:iam:org:project:roles", Map.of("admin", Map.of("t", Map.of())),
                    "scope", "orders:read")), token);
            set.accept(values);
            return deciding.resource(ZitadelResourceUrl.of(ADDRESS), values.build());
        }

        private static ZitadelDecider denies(String kind, String value) {
            return new ZitadelDecider() {
                @Override
                public Set<String> answers() {
                    return Set.of(kind);
                }

                @Override
                public List<ZitadelAnswer> decide(List<ZitadelQuestion> questions) {
                    return questions.stream().map(q -> q.subject().value().equals(value)
                            ? ZitadelAnswer.deny("no") : ZitadelAnswer.allow()).toList();
                }
            };
        }

        private static ZitadelDecider fails(String kind, RuntimeException error) {
            return new ZitadelDecider() {
                @Override
                public Set<String> answers() {
                    return Set.of(kind);
                }

                @Override
                public List<ZitadelAnswer> decide(List<ZitadelQuestion> questions) {
                    throw error;
                }
            };
        }

        @Test
        void refusesARoleTheDeciderDenies() {
            var api = api(denies("role", "admin"), v -> v.roles = List.of(ZitadelRole.of("admin")));
            assertEquals(403, status(call(api, "Bearer t")));
        }

        @Test
        void refusesAScopeTheDeciderDenies() {
            var api = api(denies("scope", "orders:read"), v -> v.scopes = List.of(ZitadelScope.of("orders:read")));
            var result = call(api, "Bearer t");
            assertEquals(403, status(result));
            assertTrue(challenge(result).contains("insufficient_scope"), challenge(result));
        }

        @Test
        void answersATemporaryErrorOfTheDeciderAsTheGuardsDo() {
            var failing = fails("role", new ZitadelAuthException(ZitadelErrorCode.SERVER_UNAVAILABLE));
            var api = api(failing, v -> v.roles = List.of(ZitadelRole.of("admin")));
            assertEquals(503, status(call(api, "Bearer t")));
        }

        @Test
        void refusesWhenTheDeciderFailsWithAnErrorThatIsNotTemporary() {
            var failing = fails("scope", new IllegalStateException("broken"));
            var api = api(failing, v -> v.scopes = List.of(ZitadelScope.of("orders:read")));
            assertEquals(403, status(call(api, "Bearer t")));
        }

        @Test
        void attachesTheErrorOfTheDeciderAsTheCauseOfTheRefusal() {
            var error = new IllegalStateException("broken");
            var api = api(fails("scope", error), v -> v.scopes = List.of(ZitadelScope.of("orders:read")));
            var result = call(api, "Bearer t");
            assertEquals(403, status(result));
            assertSame(error, ((ZitadelRefuse) result).cause());
        }
    }

    @Nested
    class AnApiNeedsNoClientId {
        @Test
        void acceptsATokenWithoutAClientId() {
            var api = new ZitadelAuth(ZitadelAuthConfig.builder().issuer(issuer.issuer()).build(),
                    ZitadelAuthOptions.builder().http(issuer).clock(clock).build())
                    .resource(ZitadelResourceUrl.of(ADDRESS), new Values().build());
            assertEquals(200, status(call(api, "Bearer " + token(Map.of()))));
        }
    }

    @Nested
    class AnIssuerWithATrailingSlashIsAConfigurationError {
        @Test
        void refusesTheTokenWithTheConfigurationStatus() {
            var slashed = new ZitadelAuth(
                    ZitadelAuthConfig.builder().issuer(issuer.issuer() + "/").clientId("app").build(),
                    ZitadelAuthOptions.builder().http(issuer).clock(clock).build());
            var api = slashed.resource(ZitadelResourceUrl.of(ADDRESS), new Values().build());
            assertEquals(500, status(call(api, "Bearer " + token(Map.of()))));
        }
    }

    @Nested
    class DocumentAndConfiguration {
        @Test
        void publishesItsMetadata() {
            var document = resource(v -> v.scopes = List.of(ZitadelScope.of("a"))).document().toMap();
            assertEquals(ADDRESS, document.get("resource"));
            assertEquals(List.of("a"), document.get("scopes_supported"));
        }

        @Test
        void takesATokenForThePortlessFormOfAnAddressWithTheDefaultPort() {
            var api = auth.resource(ZitadelResourceUrl.of(ADDRESS + ":443"));
            assertEquals(200, status(call(api, "Bearer " + token(Map.of("aud", ADDRESS)))));
        }

        @ParameterizedTest
        @ValueSource(strings = {"http://orders.example.com", "nonsense", ADDRESS + "?a=1"})
        void refusesAnAddressThatIsNoResource(String bad) {
            var error = assertThrows(ZitadelAuthException.class, () -> ZitadelResourceUrl.of(bad));
            assertEquals(ZitadelErrorCode.CONFIG_INVALID, error.code());
        }
    }

    @Nested
    class ACustomListOfAudiencesReplacesTheAddress {
        @ParameterizedTest
        @CsvSource({"client," + ADDRESS + ",401", "client,client,200", "," + ADDRESS + ",200"})
        void acceptsOnlyTheConfiguredAudiences(String listed, String audience, int expected) {
            var audiences = listed == null ? List.<ZitadelAudience>of() : List.of(ZitadelAudience.of(listed));
            var api = auth.resource(ZitadelResourceUrl.of(ADDRESS),
                    new ZitadelProtectedResource.Options(audiences, null, null, null, null, null, null, false));
            assertEquals(expected, status(call(api, "Bearer " + token(Map.of("aud", audience)))));
        }
    }

    @Nested
    class EveryChallengeNamesTheScopes {
        @ParameterizedTest
        @ValueSource(booleans = {false, true})
        void namesTheScopesInThe401Of(boolean sent) {
            var api = resource(v -> v.scopes = List.of(ZitadelScope.of("orders:read")));
            var result = call(api, sent ? "Bearer " + token(Map.of("aud", "x")) : null);
            assertTrue(challenge(result).contains("scope=\"orders:read\""), challenge(result));
        }
    }

    @Nested
    class ExpiredAndBoundAndForgedTokens {
        @ParameterizedTest
        @CsvSource({"another audience", "an expired token", "an ID token", "a bound token without a checker"})
        void refusesWithInvalidToken(String flaw) {
            String sent = switch (flaw) {
                case "another audience" -> token(Map.of("aud", "x"));
                case "an expired token" -> token(Map.of("exp", 1));
                case "an ID token" -> token(Map.of(), "JWT");
                default -> token(bound);
            };
            var result = call(resource(), "Bearer " + sent);
            assertEquals(401, status(result));
            assertTrue(challenge(result).contains("error=\"invalid_token\""), challenge(result));
        }

        @ParameterizedTest
        @CsvSource({"jti without a login trace,200", "jti with a login trace,401", "no sid and no jti,401"})
        void acceptsTheJWTAccessTokenOfZITADELV4ByItsClaims(String claims, int expected) {
            var api = resource(v -> v.callers = List.of(ZitadelPrincipalKind.USER, ZitadelPrincipalKind.SERVICE));
            var changes = switch (claims) {
                case "jti without a login trace" -> without("sid", "auth_time");
                case "no sid and no jti" -> without("sid");
                default -> new LinkedHashMap<String, Object>();
            };
            if (claims.startsWith("jti")) {
                changes.put("jti", "1");
            }
            assertEquals(expected, status(call(api, "Bearer " + token(changes, "JWT"))));
        }

        @Test
        void doesNotTakeAV4JWTWithoutALoginTraceForAUser() {
            var changes = without("sid", "auth_time");
            changes.put("jti", "1");
            // A client that is not in the audience, so that nothing shows a login.
            changes.put("client_id", "web");
            assertEquals(403, status(call(resource(), "Bearer " + token(changes, "JWT"))));
        }

        @Test
        void doesNotTakeAServiceTokenWithItsOwnUserIDForAUser() {
            var changes = without("sid", "auth_time");
            changes.put("sub", "123");
            changes.put("client_id", "robot");
            assertEquals(403, status(call(resource(), "Bearer " + token(changes))));
        }

        @Test
        void runsEveryProofChecker() {
            var calls = new AtomicInteger();
            call(resource(v -> v.proofs = List.of(passes(false, calls))), "Bearer " + token(Map.of()));
            assertEquals(1, calls.get());
        }
    }

    @Nested
    class Guard {
        @Test
        void acceptsASignedToken() {
            var result = call(resource(), "Bearer " + token(Map.of()));
            assertEquals("user-1", ((ZitadelProceed) result).principal().id().value());
        }

        @Test
        void challengesARequestWithoutAToken() {
            var result = call(resource(), null);
            assertEquals(401, status(result));
            assertEquals("Bearer resource_metadata=\"" + ADDRESS + "/.well-known/oauth-protected-resource\"",
                    challenge(result));
        }

        @ParameterizedTest
        @ValueSource(strings = {"Bearer a, Bearer b", "Bearer a b", "DPoP"})
        void answersWith400(String authorization) {
            assertEquals(400, status(call(resource(), authorization)));
        }

        @Test
        void takesAnotherSchemeForNoToken() {
            var result = call(resource(), "Basic abc");
            assertEquals(401, status(result));
            assertFalse(challenge(result).contains("error"), challenge(result));
        }

        @Test
        void refusesATokenInTheQuery() {
            var result = call(resource(), "Bearer " + token(Map.of()), ADDRESS + "/?access_token=x");
            assertEquals(400, status(result));
        }

        @Test
        void asksForAMissingScope() {
            var api = resource(v -> v.scopes = List.of(ZitadelScope.of("orders:read")));
            var result = call(api, "Bearer " + token(Map.of()));
            assertEquals(403, status(result));
            assertTrue(challenge(result).contains("error=\"insufficient_scope\", scope=\"orders:read\""),
                    challenge(result));
            assertEquals(200, status(call(api, "Bearer " + token(Map.of("scope", "orders:read")))));
        }

        @Test
        void asksTheServerAboutAnOpaqueToken() {
            issuer.answer("/introspect", 200, "{\"active\":true,\"iss\":\"" + issuer.issuer()
                    + "\",\"aud\":[\"app\"],\"sub\":\"u\",\"amr\":[\"pwd\"],\"exp\":"
                    + (clock.now().getEpochSecond() + 600) + "}");
            assertEquals(200, status(call(resource(), "Bearer opaque")));
            assertEquals("/introspect", issuer.requests().get(issuer.requests().size() - 1).url().getPath());
        }

        @Test
        void checksAProofOnceWhenAllUsesTheGuardTwice() {
            var calls = new AtomicInteger();
            var api = resource(v -> v.proofs = List.of(passes(true, calls)));
            ZitadelGuard guard = api.guard();
            var all = new ZitadelAllGuards(guard,
                    auth.guards().stepUp(new ZitadelAssurance(false, null, null), guard));
            all.decide(ZitadelHttpRequest.get(ADDRESS).withHeader("authorization", "Bearer " + token(bound)));
            assertEquals(1, calls.get());
        }
    }

    // An API with a DPoP checker, and a client with its key and bound token.
    private final class DPoPApp {
        final ZitadelDPoPSender sender = new ZitadelDPoPSender(TestKeys.signer(), clock);
        final ZitadelProtectedResource resource;
        final String token;
        final String unbound;

        DPoPApp(boolean allowBearer, ZitadelSealer nonce, boolean checks, List<ZitadelScope> scopes) {
            this(allowBearer, nonce, checks, scopes, null);
        }

        DPoPApp(boolean allowBearer, ZitadelSealer nonce, boolean checks, List<ZitadelScope> scopes,
                Integer maxProofsPerUser) {
            var checker = new ZitadelDPoPChecker(new ZitadelReplayGuard(new ZitadelMemoryCache(1000, clock)), null,
                    null, nonce, allowBearer, clock, maxProofsPerUser);
            resource = resource(v -> {
                v.proofs = checks ? List.of(checker) : null;
                v.scopes = scopes;
            });
            token = token(Map.of("cnf", Map.of("jkt", sender.thumbprint())));
            unbound = token(Map.of());
        }

        DPoPApp(boolean allowBearer) {
            this(allowBearer, null, true, null);
        }

        // What the server sees: an internal address, and a proof for the given one.
        ZitadelGuardResult send(String scheme, String value, String signedFor, String nonce) {
            var request = ZitadelHttpRequest.get("http://10.0.0.1:8080/orders");
            if (!scheme.isEmpty()) {
                request = request.withHeader("authorization", scheme + " " + value);
            }
            if (signedFor != null) {
                var proven = sender.prove(ZitadelHttpRequest.get(signedFor), ZitadelAccessToken.of(value), nonce);
                request = request.withHeader("dpop", proven.header("dpop"));
            }
            return resource.guard().decide(request);
        }

        ZitadelGuardResult send(String scheme, String value, String signedFor) {
            return send(scheme, value, signedFor, null);
        }
    }

    @Nested
    class DPoP {
        @ParameterizedTest
        @CsvSource(delimiter = '|', value = {
            "a proven token|false|200|", "the htu of another host|false|401|DPoP error=\"invalid_dpop_proof\"",
            "no proof|false|401|DPoP error=\"invalid_dpop_proof\"",
            "no token|false|401|DPoP resource_metadata=;algs=\"RS256 PS256 ES256 ES384 EdDSA\"",
            "a stolen token as bearer|false|401|DPoP error=\"invalid_token\"",
            "a stolen token, bearer allowed|true|401|Bearer error=\"invalid_token\"",
            "a bound bearer token with proof|true|401|Bearer error=\"invalid_token\"",
            "an unbound token|false|401|DPoP error=\"invalid_token\"", "an unbound token, bearer allowed|true|200|",
            "an unbound token as DPoP|true|401|DPoP error=\"invalid_token\";Bearer resource_metadata",
            "no token, bearer allowed|true|401|Bearer resource_metadata;DPoP resource_metadata"
        })
        void answers(String name, boolean allowBearer, int expected, String says) {
            var app = new DPoPApp(allowBearer);
            var result = switch (name) {
                case "a proven token" -> app.send("DPoP", app.token, ORDERS);
                case "the htu of another host" -> app.send("DPoP", app.token, "https://evil.example.com/orders");
                case "no proof" -> app.send("DPoP", app.token, null);
                case "no token", "no token, bearer allowed" -> app.send("", "", null);
                case "a stolen token as bearer", "a stolen token, bearer allowed" ->
                    app.send("Bearer", app.token, null);
                case "a bound bearer token with proof" -> app.send("Bearer", app.token, ORDERS);
                case "an unbound token", "an unbound token, bearer allowed" -> app.send("Bearer", app.unbound, null);
                default -> app.send("DPoP", app.unbound, ORDERS);
            };
            assertEquals(expected, status(result));
            for (String text : says == null ? new String[0] : says.split(";")) {
                assertTrue(challenge(result).contains(text), challenge(result));
            }
        }

        @Test
        void answers429ToAUserWithTooManyUnexpiredProofs() {
            var app = new DPoPApp(false, null, true, null, 1);
            app.send("DPoP", app.token, ORDERS);
            var response = ((ZitadelRefuse) app.send("DPoP", app.token, ORDERS)).toResponse();
            assertEquals(429, response.status());
            assertEquals("5", response.header("retry-after"));
            assertNull(response.header("www-authenticate"));
        }

        @Test
        void refusesATokenThatIsBoundToACertificateWhereOnlyDPoPIsChecked() {
            var app = new DPoPApp(true);
            var bound = token(Map.of("cnf", Map.of("x5t#S256", "x")));
            assertEquals(401, status(app.send("Bearer", bound, null)));
        }

        @ParameterizedTest
        @ValueSource(booleans = {false, true})
        void refusesTheDPoPSchemeWithTheTokenOrUnboundOnAnAPIWithoutAChecker(boolean unbound) {
            var app = new DPoPApp(false, null, false, null);
            var result = app.send("DPoP", unbound ? app.unbound : app.token, ORDERS);
            assertEquals(401, status(result));
            assertTrue(challenge(result).startsWith("Bearer error=\"invalid_token\""), challenge(result));
        }

        @Test
        void namesAMissingScope() {
            var app = new DPoPApp(false, null, true, List.of(ZitadelScope.of("x")));
            var result = app.send("DPoP", app.token, ORDERS);
            assertEquals(403, status(result));
            assertTrue(challenge(result).contains("DPoP error=\"insufficient_scope\", scope=\"x\""),
                    challenge(result));
        }

        @Test
        void answers503WhenTheCheckCannotBeDone() {
            ZitadelCache down = new ZitadelCache() {
                @Override
                public String get(String key) {
                    return null;
                }

                @Override
                public void put(String key, String value, long lifeSeconds) {
                }

                @Override
                public boolean addIfAbsent(String key, long lifeSeconds) {
                    throw new IllegalStateException("down");
                }

                @Override
                public ZitadelAddOutcome addWithinLimit(String key, long lifeSeconds, ZitadelQuota quota) {
                    throw new IllegalStateException("down");
                }
            };
            var sender = new ZitadelDPoPSender(TestKeys.signer(), clock);
            var checker = new ZitadelDPoPChecker(new ZitadelReplayGuard(down), null, null, null, false, clock);
            var api = resource(v -> v.proofs = List.of(checker));
            var token = token(Map.of("cnf", Map.of("jkt", sender.thumbprint())));
            var request = sender.prove(ZitadelHttpRequest.get(ORDERS).withHeader("authorization", "DPoP " + token),
                    ZitadelAccessToken.of(token), null);
            var result = api.guard().decide(request);
            assertEquals(503, status(result));
            assertEquals("", challenge(result));
        }
    }

    @Nested
    class ADPoPNonceReachesTheClient {
        @Test
        void asksForANonceTakesItAndSendsTheNextOne() {
            var nonce = new ZitadelSealer(List.of(ZitadelSecret.of(ZitadelFakeUser.TEST_SECRET)));
            var app = new DPoPApp(false, nonce, true, null);
            var first = app.send("DPoP", app.token, ORDERS);
            assertEquals(401, status(first));
            assertTrue(challenge(first).contains("error=\"use_dpop_nonce\""), challenge(first));
            String asked = ((ZitadelRefuse) first).toResponse().header("dpop-nonce");
            assertEquals(200, status(app.send("DPoP", app.token, ORDERS, asked)));
            clock.advance(java.time.Duration.ofSeconds(180));
            var old = app.send("DPoP", app.token, ORDERS, asked);
            assertEquals(200, status(old));
            assertNotNull(((ZitadelProceed) old).headers().get("dpop-nonce"));
        }
    }

    @Nested
    class TheDocumentOfADPoPAPI {
        @ParameterizedTest
        @CsvSource({"a bearer API,false,false", "a DPoP API,true,false", "an API with both,true,true"})
        void describes(String name, boolean checks, boolean allowBearer) {
            var document = new DPoPApp(allowBearer, null, checks, null).resource.document().toMap();
            assertEquals(checks ? List.of("RS256", "PS256", "ES256", "ES384", "EdDSA") : null,
                    document.get("dpop_signing_alg_values_supported"));
            assertEquals(checks && !allowBearer ? Boolean.TRUE : null,
                    document.get("dpop_bound_access_tokens_required"));
        }
    }

    @Nested
    class ABodyStaysReadableAfterACheck {
        @Test
        void leavesTheSignedBodyToTheHandlerBehindAPublicAddress() {
            var signer = TestKeys.signer();
            var api = resource(v -> v.proofs = List.of(
                    new ZitadelHttpSignatureChecker(List.of(signer.publicKey()), clock)));
            var token = token(Map.of());
            var signed = new ZitadelHttpSignatureSender(signer, null, clock).prove(
                    ZitadelHttpRequest.of("POST", ORDERS).withHeader("authorization", "Bearer " + token)
                            .withBody("order"),
                    ZitadelAccessToken.of(token), null);
            // The signature covers the public address, the server sees its own.
            var seen = signed.withUrl(java.net.URI.create("http://10.0.0.1:8080/orders"));
            assertEquals(200, status(api.guard().decide(seen)));
            assertEquals("order", new String(seen.body(), StandardCharsets.UTF_8));
        }
    }
}
