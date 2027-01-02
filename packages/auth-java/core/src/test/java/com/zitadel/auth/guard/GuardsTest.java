package com.zitadel.auth.guard;

import static org.junit.jupiter.api.Assertions.*;

import com.zitadel.auth.TestKeys;
import com.zitadel.auth.ZitadelAuth;
import com.zitadel.auth.ZitadelAuthOptions;
import com.zitadel.auth.authorize.ZitadelAssurance;
import com.zitadel.auth.config.ZitadelAuthConfig;
import com.zitadel.auth.config.ZitadelSignInOptions;
import com.zitadel.auth.credential.ZitadelAccessToken;
import com.zitadel.auth.credential.ZitadelSecret;
import com.zitadel.auth.dialect.ZitadelDialect;
import com.zitadel.auth.dialect.ZitadelExpectation;
import com.zitadel.auth.dialect.ZitadelPrincipal;
import com.zitadel.auth.dialect.ZitadelPrincipalKind;
import com.zitadel.auth.dialect.ZitadelTokenVerifier;
import com.zitadel.auth.dialect.ZitadelV4Dialect;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import com.zitadel.auth.identifier.ZitadelAudience;
import com.zitadel.auth.identifier.ZitadelIssuer;
import com.zitadel.auth.identifier.ZitadelProjectId;
import com.zitadel.auth.identifier.ZitadelResourceUrl;
import com.zitadel.auth.identifier.ZitadelRole;
import com.zitadel.auth.identifier.ZitadelScope;
import com.zitadel.auth.identifier.ZitadelTeamId;
import com.zitadel.auth.identifier.ZitadelUserId;
import com.zitadel.auth.jose.ZitadelClaims;
import com.zitadel.auth.permission.ZitadelAction;
import com.zitadel.auth.permission.ZitadelAnswer;
import com.zitadel.auth.permission.ZitadelDecider;
import com.zitadel.auth.permission.ZitadelObjectRef;
import com.zitadel.auth.permission.ZitadelPermissions;
import com.zitadel.auth.permission.ZitadelQuestion;
import com.zitadel.auth.port.ZitadelHttpRequest;
import com.zitadel.auth.port.ZitadelHttpResponse;
import com.zitadel.auth.port.ZitadelMemoryCache;
import com.zitadel.auth.proof.ZitadelDPoPChecker;
import com.zitadel.auth.proof.ZitadelDPoPSender;
import com.zitadel.auth.proof.ZitadelProofChecker;
import com.zitadel.auth.proof.ZitadelReplayGuard;
import com.zitadel.auth.resource.ZitadelProtectedResource;
import com.zitadel.auth.session.ZitadelSessions;
import com.zitadel.auth.session.ZitadelUserSession;
import com.zitadel.auth.session.ZitadelUserSessionSource;
import com.zitadel.auth.telemetry.ZitadelAttributes;
import com.zitadel.auth.telemetry.ZitadelTelemetry;
import com.zitadel.auth.testkit.ZitadelFakeIssuer;
import com.zitadel.auth.testkit.ZitadelFakeUser;
import com.zitadel.auth.testkit.ZitadelFixedClock;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.List;
import java.util.Map;
import java.util.Set;
import java.util.concurrent.atomic.AtomicInteger;
import java.util.function.Function;
import com.zitadel.auth.permission.ZitadelScopeDecider;
import org.junit.jupiter.api.Nested;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.function.Executable;
import org.junit.jupiter.params.ParameterizedTest;
import org.junit.jupiter.params.provider.CsvSource;
import org.junit.jupiter.params.provider.ValueSource;

class GuardsTest {
    private static final String URL = "https://app.example.com/orders?a=1";
    private static final ZitadelRole ADMIN = ZitadelRole.of("admin");

    private final ZitadelFixedClock clock = new ZitadelFixedClock(1_800_000_000L);
    private final ZitadelFakeIssuer issuer = new ZitadelFakeIssuer("https://issuer.example.com", clock);
    private final ZitadelExpectation expectation = new ZitadelExpectation(ZitadelIssuer.of(issuer.issuer()),
            ZitadelAudience.of("app"));
    private final List<Object> codes = new ArrayList<>();

    private ZitadelAuth auth() {
        return auth(null);
    }

    private ZitadelAuth auth(ZitadelDecider decider) {
        return auth(decider, null);
    }

    private ZitadelAuth auth(ZitadelDecider decider, ZitadelDialect dialect) {
        var telemetry = new ZitadelTelemetry() {
            @Override
            public <T> T observe(String span, Map<String, Object> attributes, Function<Map<String, Object>, T> work) {
                T result = work.apply(attributes);
                if (span.equals(ZitadelAttributes.SPAN_GUARD_DECIDE)) {
                    codes.add(attributes.get(ZitadelAttributes.ERROR_CODE));
                }
                return result;
            }
        };
        return new ZitadelAuth(ZitadelAuthConfig.builder().issuer(issuer.issuer()).clientId("app")
                .redirectUrl("https://app.example.com/auth/callback").secrets(ZitadelFakeUser.TEST_SECRET)
                .lifetime(3600, 86_400).build(),
                ZitadelAuthOptions.builder().http(issuer).clock(clock).telemetry(telemetry).decider(decider)
                        .dialect(dialect).build());
    }

    private ZitadelFakeUser user() {
        return ZitadelFakeUser.named("user-1").inTeam("t");
    }

    private String cookie(ZitadelFakeUser user) {
        return user.request("GET", "/", clock).header("cookie");
    }

    private ZitadelHttpRequest get() {
        return ZitadelHttpRequest.get(URL).withHeader("accept", "text/html");
    }

    private ZitadelHttpRequest signedIn(ZitadelFakeUser user) {
        return get().withHeader("cookie", cookie(user));
    }

    private ZitadelHttpRequest signedIn() {
        return signedIn(user());
    }

    private String apiToken() {
        return issuer.sign(Map.of("sub", "ada", "aud", "app", "amr", List.of("pwd")));
    }

    private ZitadelHttpRequest bearer(String token) {
        return get().withHeader("authorization", "Bearer " + token);
    }

    private static int status(ZitadelGuardResult result) {
        return switch (result) {
            case ZitadelProceed ignored -> 200;
            case ZitadelRedirect ignored -> 302;
            case ZitadelRefuse refuse -> refuse.status();
        };
    }

    private static int status(ZitadelGuard guard, ZitadelHttpRequest request) {
        return status(guard.decide(request));
    }

    private static String challenge(ZitadelGuardResult result) {
        return ((ZitadelRefuse) result).toResponse().header("www-authenticate");
    }

    private static String caller(ZitadelGuardResult result) {
        return ((ZitadelProceed) result).principal().id().value();
    }

    private ZitadelRejectOptions tokens(ZitadelPrincipalKind... callers) {
        return ZitadelRejectOptions.of(expectation, callers);
    }

    private static ZitadelGuard passing(String id, AtomicInteger calls) {
        return (request, context) -> {
            calls.incrementAndGet();
            return new ZitadelProceed(id == null ? null : principal(id), null);
        };
    }

    private static ZitadelPrincipal principal(String id) {
        return new ZitadelV4Dialect().principal(new ZitadelClaims(Map.of("sub", id, "auth_time", 1L, "amr",
                List.of("mfa"))));
    }

    @Nested
    class BuiltInGuards {
        private final ZitadelAuth auth = auth();
        private final ZitadelGuard login = auth.guards().login();
        private final ZitadelAssurance mfa = new ZitadelAssurance(true, null, null);

        @Test
        void letsASessionThrough() {
            assertEquals("user-1", caller(login.decide(signedIn())));
        }

        @Test
        void sendsAUserWithoutASessionToTheLogin() {
            var redirect = (ZitadelRedirect) login.decide(get());
            assertTrue(redirect.location().contains("/authorize?"));
            assertTrue(redirect.cookies().get(0).contains("zitadel-attempt"));
        }

        @Test
        void refusesANonBrowserCallerWithoutASessionWithAChallenge() {
            var refused = (ZitadelRefuse) login.decide(get().withHeader("accept", "application/json"));
            assertEquals(401, refused.status());
            assertEquals("Bearer", challenge(refused));
        }

        @Test
        void refusesAPageLoadThatCarriesAnAuthorizationHeader() {
            var refused = (ZitadelRefuse) login.decide(get().withHeader("authorization", "Bearer " + apiToken()));
            assertEquals(401, refused.status());
            assertEquals("Bearer", challenge(refused));
        }

        @Test
        void refusesAWriteWithoutASessionWithAChallenge() {
            var refused = (ZitadelRefuse) login.decide(ZitadelHttpRequest.of("POST", URL)
                    .withHeader("accept", "text/html"));
            assertEquals(401, refused.status());
            assertEquals("Bearer", challenge(refused));
        }

        @Test
        void sendsAHeadPageLoadThatAcceptsHtmlAmongOthersToTheLogin() {
            var head = ZitadelHttpRequest.of("HEAD", URL).withHeader("accept", "application/json, text/html;q=0.9");
            assertEquals(302, status(login, head));
        }

        @Test
        void answersARoleOfANonBrowserCallerWithAChallenge() {
            var refused = (ZitadelRefuse) auth.guards().role(ADMIN)
                    .decide(get().withHeader("accept", "application/json"));
            assertEquals(401, refused.status());
            assertEquals("Bearer", challenge(refused));
        }

        @Test
        void answersAWeakSessionOfANonBrowserCallerWithAChallenge() {
            var weak = auth.guards().stepUp(mfa).decide(signedIn().withHeader("accept", "application/json"));
            assertEquals(401, status(weak));
            assertTrue(challenge(weak).contains("insufficient_user_authentication"));
        }

        @Test
        void answers401OnAnApiRoute() {
            var missing = auth.guards().reject().decide(get());
            assertEquals(401, status(missing));
            assertEquals("Bearer", challenge(missing));
        }

        @Test
        void acceptsASessionOnAnApiRoute() {
            assertEquals(200, status(auth.guards().reject(), signedIn()));
        }

        @Test
        void acceptsAServiceTokenOnlyWhereServicesAreCallers() {
            var service = issuer.serviceToken("svc", "app");
            var open = auth.guards().reject(tokens(ZitadelPrincipalKind.USER, ZitadelPrincipalKind.SERVICE));
            assertEquals("svc", caller(open.decide(bearer(service))));
            assertEquals(403, status(auth.guards().reject(tokens()), bearer(service)));
        }

        @Test
        void answersAnApiCallerWithAChallengeAfterTheGuardOfTheApi() {
            var guard = auth.guards().stepUp(mfa, auth.guards().reject(tokens()));
            var weak = guard.decide(bearer(apiToken()));
            assertTrue(challenge(weak).contains("insufficient_user_authentication"));
        }

        @Test
        void startsANewLoginForAWebSessionThatIsTooWeak() {
            var again = (ZitadelRedirect) auth.guards().stepUp(mfa).decide(signedIn());
            assertTrue(again.location().contains("acr_values=mfa"));
        }

        @Test
        void letsAStrongEnoughLoginPass() {
            assertEquals(200, status(auth.guards().stepUp(mfa), signedIn(user().withMfa())));
        }

        @Test
        void refusesToBuildAStepUpWithAMaximumAgeOf0() {
            assertThrows(ZitadelAuthException.class,
                    () -> auth.guards().stepUp(new ZitadelAssurance(false, 0L, null)));
        }

        @Test
        void passesARequestThatEveryGuardPasses() {
            var all = new ZitadelAllGuards(login, auth.guards().role(ADMIN));
            assertEquals(200, status(all, signedIn(user().withRole("admin"))));
        }

        @Test
        void stopsAtTheFirstGuardThatDoesNotProceed() {
            var calls = new AtomicInteger();
            ZitadelGuard refusing = (request, context) -> ZitadelRefuse.of(403, ZitadelErrorCode.PERMISSION_MISSING);
            assertEquals(403, status(new ZitadelAllGuards(refusing, passing("a", calls)), get()));
            assertEquals(0, calls.get());
        }

        @Test
        void refusesAnEmptyList() {
            assertThrows(ZitadelAuthException.class, () -> new ZitadelAllGuards());
        }

        @Test
        void namesABadBearerTokenInTheChallenge() {
            var result = auth.guards().reject(tokens()).decide(bearer("nonsense"));
            assertEquals("Bearer error=\"invalid_token\"", challenge(result));
        }

        @Test
        void answersAnAmbiguousBearerWith400() {
            var result = auth.guards().reject(tokens())
                    .decide(bearer("a b").withHeader("cookie", cookie(user())));
            assertEquals(400, status(result));
            assertEquals("Bearer error=\"invalid_request\"", challenge(result));
        }

        @Test
        void checksTheCallerOfTheGuardBeforeIt() {
            var all = new ZitadelAllGuards(auth.guards().reject(tokens()), auth.guards().stepUp(mfa));
            assertTrue(challenge(all.decide(bearer(apiToken()))).contains("insufficient_user_authentication"));
        }

        @ParameterizedTest
        @ValueSource(booleans = {false, true})
        void doesNotSendAPostToTheLoginPage(boolean stepUp) {
            var post = ZitadelHttpRequest.of("POST", URL);
            var guard = stepUp ? auth.guards().stepUp(mfa) : login;
            assertEquals(401, status(guard, stepUp ? post.withHeader("cookie", cookie(user())) : post));
        }

        @Test
        void runsTheInnerGuardAlsoWithACallerThatAMiddlewareFound() {
            var calls = new AtomicInteger();
            var context = new ZitadelGuardContext();
            context.principal = principal("a");
            var result = auth.guards().stepUp(mfa, passing(null, calls)).decide(get(), context);
            assertEquals(1, calls.get());
            assertEquals("refuse", result.kind());
        }

        @Test
        void handsACallerOfAllOnlyToTheGuardThatFoundIt() {
            var first = new AtomicInteger();
            var second = new AtomicInteger();
            var inner = passing("a", first);
            var all = new ZitadelAllGuards(inner, auth.guards().stepUp(mfa, inner),
                    auth.guards().stepUp(mfa, passing("b", second)));
            assertEquals(403, status(all, get()));
            assertEquals(1, first.get());
            assertEquals(1, second.get());
        }

        @Test
        void letsALoginGuardInsideAllTakeTheCheckedTokenCaller() {
            var all = new ZitadelAllGuards(auth.guards().reject(tokens()), auth.guards().actor(List.of()));
            assertEquals(200, status(all, bearer(apiToken())));
        }

        @Test
        void doesNotLetLoginReuseAServiceCallerThatAnEarlierGuardFound() {
            var all = new ZitadelAllGuards(
                    auth.guards().reject(tokens(ZitadelPrincipalKind.USER, ZitadelPrincipalKind.SERVICE)),
                    auth.guards().actor(List.of()));
            assertEquals(401, status(all, bearer(issuer.serviceToken("svc", "app"))));
        }

        @Test
        void appliesTheCallersOfALaterApiGuardToTheCheckedCaller() {
            var both = auth.guards().reject(tokens(ZitadelPrincipalKind.USER, ZitadelPrincipalKind.SERVICE));
            var later = auth.guards().stepUp(mfa, auth.guards().reject(tokens()));
            var result = new ZitadelAllGuards(both, later).decide(bearer(issuer.serviceToken("svc", "app")));
            assertEquals(403, status(result));
            assertNull(challenge(result));
        }

        @Test
        void givesAGuardWithoutSessionsNoCallerOfASession() {
            var tokenOnly = new ZitadelRejectGuard(
                    new ZitadelGuardParts(null, null, null, null, null, null, 0, null, null, null, null), null);
            var all = new ZitadelAllGuards(login, auth.guards().stepUp(mfa, tokenOnly));
            assertEquals(401, status(all, signedIn()));
        }

        @Test
        void refusesAGuardThatFindsAnotherCaller() {
            var all = new ZitadelAllGuards(passing("a", new AtomicInteger()), passing("b", new AtomicInteger()));
            assertEquals(403, status(all, get()));
        }

        @ParameterizedTest
        @CsvSource({
            "sec-fetch-site,cross-site,GET,200", "sec-fetch-site,same-origin,POST,200",
            "sec-fetch-site,none,POST,200", "x-none,a,DELETE,200", "origin,https://app.example.com,PUT,200",
            "sec-fetch-site,same-site,POST,403", "sec-fetch-site,cross-site,PATCH,403",
            "origin,https://evil.example.com,POST,403", "origin,null,POST,403"
        })
        void answersARequestWithASession(String header, String value, String method, int expected) {
            var request = ZitadelHttpRequest.of(method, URL).withHeader("cookie", cookie(user()))
                    .withHeader(header, value);
            assertEquals(expected, status(login, request));
            assertEquals(expected, status(auth.guards().reject(), request));
        }

        @Test
        void letsATokenWriteFromAnotherSite() {
            var request = ZitadelHttpRequest.of("POST", URL).withHeader("authorization", "Bearer " + apiToken())
                    .withHeader("sec-fetch-site", "cross-site");
            assertEquals(200, status(auth.guards().reject(tokens()), request));
        }

        @Test
        void givesAllNoCallerThatOnlyAMiddlewareFound() {
            var guard = auth.guards().stepUp(mfa, new ZitadelAllGuards(passing(null, new AtomicInteger())));
            var context = new ZitadelGuardContext();
            context.principal = principal("a");
            assertEquals("refuse", guard.decide(get(), context).kind());
        }
    }

    @Nested
    class ActorGuard {
        private final ZitadelAuth auth = auth();

        private ZitadelHttpRequest actingFor(String actor) {
            var session = ZitadelFakeUser.session(clock).actor(ZitadelUserId.of(actor)).build();
            var cookies = auth.sessions().save(session);
            return get().withHeader("cookie",
                    String.join("; ", cookies.stream().map(c -> c.split(";", 2)[0]).toList()));
        }

        @Test
        void refusesACallerThatActsForAnotherPerson() {
            var request = actingFor("boss");
            assertEquals(403, status(auth.guards().actor(List.of()), request));
            assertEquals(200, status(auth.guards().actor(List.of(ZitadelUserId.of("boss"))), request));
        }

        @Test
        void letsACallerThatActsForNobodyPass() {
            assertEquals(200, status(auth.guards().actor(List.of()), signedIn()));
        }

        @Test
        void refusesAnActorThatIsNotAllowed() {
            var guard = auth.guards().actor(List.of(ZitadelUserId.of("support")));
            assertEquals(403, status(guard, actingFor("eve")));
        }

        @Test
        void refusesWhenTheInnerGuardPassesWithoutACaller() {
            ZitadelGuard nobody = (request, context) -> ZitadelProceed.anonymous();
            assertEquals(403, status(new ZitadelActorGuard(nobody, null), get()));
        }
    }

    @Nested
    class ARefusalWithoutACauseIsRecorded {
        @Test
        void recordsTheCodeOnTheSpanOfTheGuard() {
            var auth = auth();
            var request = signedIn();
            assertEquals(403, status(auth.guards().role(ADMIN), request));
            assertEquals(List.of("permission_missing"), codes);
        }
    }

    @Nested
    class PermissionGuard {
        private final ZitadelObjectRef object = new ZitadelObjectRef("order", "1");
        private final ZitadelAction edit = ZitadelAction.of("edit");

        @ParameterizedTest
        @CsvSource({"orders:read,200", "admin,403"})
        void answersTheScopeWith(String scope, int expected) {
            var guard = auth().guards().scope(ZitadelScope.of(scope));
            assertEquals(expected, status(guard, signedIn(user().withScope("orders:read"))));
        }

        @ParameterizedTest
        @CsvSource({"allows,200", "refuses,403", "allowsForAnObject,200", "isDown,503", "isBroken,403"})
        void followsADeciderThat(String behaviour, int expected) {
            var decider = new ZitadelDecider() {
                @Override
                public Set<String> answers() {
                    return Set.of("action");
                }

                @Override
                public List<ZitadelAnswer> decide(List<ZitadelQuestion> questions) {
                    if (behaviour.equals("isDown")) {
                        throw new ZitadelAuthException(ZitadelErrorCode.SERVER_UNAVAILABLE);
                    }
                    if (behaviour.equals("isBroken")) {
                        throw new IllegalStateException("boom");
                    }
                    return questions.stream().map(q -> new ZitadelAnswer(behaviour.startsWith("allows"), null)).toList();
                }
            };
            var auth = auth(decider);
            var guard = behaviour.equals("allowsForAnObject") ? auth.guards().permission(edit, object)
                    : auth.guards().permission(edit);
            assertEquals(expected, status(guard, signedIn()));
        }

        @Test
        void refusesToBuildForAnActionWithoutADecider() {
            assertThrows(ZitadelAuthException.class,
                    () -> auth().guards().permission(ZitadelAction.of("read")));
        }
    }

    @Nested
    class ARoleGuardNeedsATeam {
        @ParameterizedTest
        @CsvSource({"t,t,200", "other,t,403", "none,none,403", "none,t,403"})
        void answers(String team, String roleTeam, int expected) {
            var auth = auth(null, new ZitadelV4Dialect());
            var session = ZitadelFakeUser.session(clock)
                    .team(team.equals("none") ? null : ZitadelTeamId.of(team))
                    .claims(roleTeam.equals("none") ? Map.of()
                            : Map.of("urn:zitadel:iam:org:project:roles",
                                    Map.of("admin", Map.of(roleTeam, "example.com"))))
                    .build();
            var cookies = auth.sessions().save(session);
            var request = get().withHeader("cookie",
                    String.join("; ", cookies.stream().map(c -> c.split(";", 2)[0]).toList()));
            assertEquals(expected, status(auth.guards().role(ADMIN), request));
        }

        @Test
        void looksAtTheNamedTeam() {
            var guard = auth().guards().role(ADMIN, null, ZitadelTeamId.of("other"));
            assertEquals(403, status(guard, signedIn(user().withRole("admin"))));
        }
    }

    // An application of the hosted mode. The server answers each probe with the status, and with a user of the
    // project on 200.
    private static ZitadelGuards hosted(int status, ZitadelSignInOptions signIn) {
        var config = ZitadelAuthConfig.builder().issuer("https://id.example.com")
                .projectId("abc").projectSecret("x");
        if (signIn != null) {
            config.signIn(signIn);
        }
        return new ZitadelAuth(config.build(), ZitadelAuthOptions.builder()
                .http((request, timeout) -> ZitadelHttpResponse.json(status,
                        "{\"session_id\":\"s\",\"project_id\":\"abc\",\"user_id\":\"ada\"}"))
                .build()).guards();
    }

    private static ZitadelHttpRequest page(String target) {
        return ZitadelHttpRequest.get("https://app.example.com" + target)
                .withHeader("cookie", "__Host-zitadel_session_abc=tok").withHeader("accept", "text/html");
    }

    @Nested
    class AHostedUserPassesTheLoginGuard {
        @Test
        void namesTheCaller() {
            assertEquals("ada", caller(hosted(200, null).login().decide(page("/a"))));
        }
    }

    @Nested
    class AHostedGuardSendsToTheLoginPage {
        @Test
        void keepsTheRequestedPageAndClearsTheRefusedCookie() {
            var guard = hosted(401, new ZitadelSignInOptions(null, null, "acme")).login();
            var request = page("/reports?tab=open");
            var context = new ZitadelGuardContext();
            var redirect = (ZitadelRedirect) guard.decide(request, context);
            assertEquals("/login?next=%2Freports%3Ftab%3Dopen&team_id=acme", redirect.location());
            assertEquals(1, context.cookies(request).size());
        }
    }

    @Nested
    class AGuardCanHaveItsOwnSignInOptions {
        @Test
        void replacesThoseOfTheSettings() {
            var guard = hosted(401, null).login(new ZitadelSignInOptions(null, "reauth", null));
            var redirect = (ZitadelRedirect) guard.decide(page("/a"));
            assertEquals("/login?flow_purpose=reauth&next=%2Fa", redirect.location());
        }

        @Test
        void refusesWrongOnes() {
            var guard = hosted(401, null).login(new ZitadelSignInOptions(null, "other", null));
            assertEquals(500, status(guard, page("/a")));
        }
    }

    @Nested
    class AHostedGuardRefusesAWrite {
        @Test
        void answers401() {
            var request = ZitadelHttpRequest.of("POST", "https://app.example.com/a")
                    .withHeader("cookie", "__Host-zitadel_session_abc=tok");
            assertEquals(401, status(hosted(401, null).login(), request));
        }
    }

    @Nested
    class ALoginPageBehindItsGuardIsAnError {
        @Test
        void answers500InsteadOfALoop() {
            assertEquals(500, status(hosted(401, null).login(), page("/login/")));
        }
    }

    @Nested
    class AChainChecksTheCallerItReturns {
        private final ZitadelAuth app = auth();
        private final ZitadelAssurance mfa = new ZitadelAssurance(true, null, null);
        private final ZitadelGuard resource = app.resource(ZitadelResourceUrl.of("https://app.example.com"),
                new ZitadelProtectedResource.Options(List.of(ZitadelAudience.of("app")), null, null, null, null,
                        null, null, false))
                .guard();

        private ZitadelHttpRequest mixed(ZitadelFakeUser stored, Map<String, Object> claims) {
            Map<String, Object> token = new java.util.HashMap<>(
                    Map.of("sub", "bob", "aud", "app", "amr", List.of("pwd")));
            token.putAll(claims);
            return signedIn(stored).withHeader("authorization", "Bearer " + issuer.sign(token));
        }

        private ZitadelFakeUser admin() {
            return user().withRole("admin");
        }

        @Test
        void refusesATokenWithoutTheRoleNextToTheSessionOfAnAdmin() {
            var all = new ZitadelAllGuards(resource, app.guards().role(ADMIN));
            assertEquals(403, status(all, mixed(admin(), Map.of())));
        }

        @Test
        void refusesStepUpOnTheTokenCallerNextToAStrongerSession() {
            var all = new ZitadelAllGuards(resource, app.guards().stepUp(mfa));
            assertEquals(401, status(all, mixed(admin().withMfa(), Map.of())));
        }

        @Test
        void refusesAnActorTokenNextToTheSessionOfACallerWithoutAnActor() {
            var all = new ZitadelAllGuards(resource, app.guards().actor(List.of()));
            assertEquals(403, status(all, mixed(admin(), Map.of("act", Map.of("sub", "eve")))));
        }

        @Test
        void checksTheTokenCallerNextToAWeakerSession() {
            var all = new ZitadelAllGuards(resource, app.guards().stepUp(mfa));
            assertEquals("bob", caller(all.decide(mixed(admin(), Map.of("amr", List.of("mfa"))))));
        }

        @Test
        void refusesAResourceGuardThatFindsAnotherCallerThanTheSession() {
            var all = new ZitadelAllGuards(app.guards().login(), resource);
            assertEquals(401, status(all, mixed(admin(), Map.of())));
        }

        @Test
        void doesNotPassTheRoleOfAnotherInstanceOnTheTokenCaller() {
            var all = new ZitadelAllGuards(resource, auth().guards().role(ADMIN));
            assertEquals(401, status(all, mixed(admin(), Map.of())));
        }

        @Test
        void refusesStackedGuardsThatFindDifferentCallers() {
            var context = new ZitadelGuardContext();
            var request = mixed(admin(), Map.of());
            assertEquals(200, status(context.approve(resource, resource.decide(request, context))));
            assertEquals(401, status(context.approve(app.guards().role(ADMIN), app.guards().role(ADMIN).decide(request, context))));
        }
    }

    @Nested
    class ATokenDecidesTheRequest {
        private final ZitadelAuth app = auth();

        private ZitadelHttpRequest badTokenBesideACookie() {
            return signedIn().withHeader("authorization", "Bearer nonsense");
        }

        @Test
        void refusesABadTokenNextToAGoodCookie() {
            assertEquals(401, status(app.guards().login(), badTokenBesideACookie()));
        }

        @Test
        void givesTheHandlerNoSessionForABadTokenNextToAGoodCookie() {
            var opened = app.middleware().open(badTokenBesideACookie());
            assertNull(opened.response());
            assertNull(opened.session());
        }

        @Test
        void doesNotUseTheCookieOfALoginGuardNextToAToken() {
            assertEquals(200, status(app.guards().login(), signedIn()));
            assertEquals(401, status(app.guards().login(), bearer(apiToken()).withHeader("cookie", cookie(user()))));
        }

        @Test
        void refusesTwoInstancesThatFindDifferentCallers() {
            var all = new ZitadelAllGuards(guardVerifying("ada"), guardVerifying("bob"));
            assertEquals(403, status(all, bearer(apiToken())));
        }

        private ZitadelGuard guardVerifying(String user) {
            ZitadelTokenVerifier verifier = (token, want) -> principal(user);
            var instance = new ZitadelAuth(ZitadelAuthConfig.builder().issuer(issuer.issuer()).clientId("app")
                    .redirectUrl("https://app.example.com/auth/callback").secrets(ZitadelFakeUser.TEST_SECRET)
                    .lifetime(3600, 86_400).build(),
                    ZitadelAuthOptions.builder().http(issuer).clock(clock).tokenVerifier(verifier).build());
            return instance.resource(ZitadelResourceUrl.of("https://app.example.com"),
                    new ZitadelProtectedResource.Options(List.of(ZitadelAudience.of("app")), null, null, null, null,
                            null, null, false)).guard();
        }
    }

    @Nested
    class AGuardReusesOnlyTheCallerOfItsOwnInstance {
        private final ZitadelAuth first = auth();
        private final ZitadelAuth second = otherInstance();

        private ZitadelAuth otherInstance() {
            return new ZitadelAuth(ZitadelAuthConfig.builder().issuer(issuer.issuer()).clientId("app")
                    .redirectUrl("https://app.example.com/auth/callback").secrets("another-secret-of-more-than-32-bytes")
                    .lifetime(3600, 86_400).build(),
                    ZitadelAuthOptions.builder().http(issuer).clock(clock).build());
        }

        @Test
        void doesNotReuseTheCallerOfThisInstanceOnARejectGuardOfAnother() {
            var all = new ZitadelAllGuards(first.guards().login(),
                    second.guards().stepUp(new ZitadelAssurance(true, null, null),
                            second.guards().reject(tokens())));
            assertEquals(401, status(all, signedIn()));
        }

        @Test
        void doesNotPassTheLoginOfAnotherInstanceOnTheCallerOfThisOne() {
            var all = new ZitadelAllGuards(first.guards().login(), second.guards().login());
            assertEquals(302, status(all, signedIn()));
        }

        @Test
        void doesNotPassTheRoleOfAnotherInstanceOnTheCallerOfThisOne() {
            var all = new ZitadelAllGuards(first.guards().login(), second.guards().role(ADMIN));
            assertNotEquals(200, status(all, signedIn()));
        }

        @Test
        void runsTheLoginOfAnotherInstanceAfterACallerOfThisOne() {
            var all = new ZitadelAllGuards(first.guards().reject(tokens()), second.guards().actor(List.of()));
            assertEquals(401, status(all, bearer(apiToken())));
        }
    }

    @Nested
    class AHostedGuardAnswers503WithoutAVerdict {
        @Test
        void keepsTheCookie() {
            var request = page("/a");
            var context = new ZitadelGuardContext();
            assertEquals(503, status(hosted(500, null).login().decide(request, context)));
            assertEquals(List.of(), context.cookies(request));
        }
    }

    @Nested
    class SignedOutGuard {
        @ParameterizedTest
        @CsvSource({
            "200,/login,302,/home", "401,/login,200,", "500,/login,200,", "200,/login?flow=1,200,",
            "200,/login?auth_request=1,200,", "200,/login?flow_purpose=reauth,200,",
            "200,/login?flow_purpose=login,302,/home", "200,/home/,500,"
        })
        void handles(int server, String target, int expected, String location) {
            var result = hosted(server, null).signedOut("/home").decide(page(target));
            assertEquals(expected, status(result));
            assertEquals(location, result instanceof ZitadelRedirect redirect ? redirect.location() : null);
        }
    }

    @Nested
    class AVisitorOfTheSignedOutPageHasNoCaller {
        @ParameterizedTest
        @ValueSource(ints = {401, 500})
        void passesWithoutOneAfter(int server) {
            var result = hosted(server, null).signedOut("/home").decide(page("/login"));
            assertNull(((ZitadelProceed) result).principal());
        }
    }

    @Nested
    class ASignedOutGuardNeedsALocalTarget {
        @Test
        void refusesAnotherSite() {
            var guards = hosted(200, null);
            assertThrows(ZitadelAuthException.class, () -> guards.signedOut("//evil.example"));
        }
    }

    @Nested
    class ARejectGuardChecksProofs {
        private final ZitadelResourceUrl api = ZitadelResourceUrl.of("https://orders.example.com");
        private final ZitadelDPoPSender sender = new ZitadelDPoPSender(TestKeys.signer(), com.zitadel.auth.port.ZitadelClock.SYSTEM);
        private final ZitadelProofChecker checker = new ZitadelDPoPChecker(
                new ZitadelReplayGuard(new ZitadelMemoryCache()));
        private final ZitadelGuardParts parts = new ZitadelGuardParts(null, new ZitadelV4Dialect(), null,
                (token, want) -> new ZitadelV4Dialect().principal(new ZitadelClaims(Map.of("sub", "ada",
                        "auth_time", 1L, "cnf", Map.of("jkt", sender.thumbprint()))), token),
                null, clock, 0, null, null, null, null);

        private ZitadelGuard guard(boolean proofs) {
            return new ZitadelRejectGuard(parts, new ZitadelRejectOptions(null, expectation,
                    proofs ? api : null, proofs ? List.of(checker) : null, false));
        }

        private ZitadelHttpRequest request(String kind) {
            var request = ZitadelHttpRequest.get(api.value() + "/orders");
            return switch (kind) {
                case "bearer" -> request.withHeader("authorization", "Bearer at");
                case "signed" -> sender.prove(request, ZitadelAccessToken.of("at"), null);
                default -> request;
            };
        }

        @ParameterizedTest
        @CsvSource(delimiter = '|', value = {
            "true|signed|200|", "true|bearer|401|DPoP error=\"invalid_token\"",
            "false|bearer|401|Bearer error=\"invalid_token\"", "false|signed|401|Bearer error=\"invalid_token\"",
            "true|none|401|DPoP algs="
        })
        void answers(boolean proofs, String kind, int expected, String says) {
            var result = guard(proofs).decide(request(kind));
            assertEquals(expected, status(result));
            if (says != null) {
                assertTrue(challenge(result).startsWith(says), challenge(result));
            }
        }

        @Test
        void answers429ToAUserWithTooManyUnexpiredProofs() {
            var one = new ZitadelDPoPChecker(new ZitadelReplayGuard(new ZitadelMemoryCache()), null, null, null,
                    false, com.zitadel.auth.port.ZitadelClock.SYSTEM, 1);
            var guard = new ZitadelRejectGuard(parts,
                    new ZitadelRejectOptions(null, expectation, api, List.of(one), false));
            guard.decide(request("signed"));
            var response = ((ZitadelRefuse) guard.decide(request("signed"))).toResponse();
            assertEquals(429, response.status());
            assertEquals("5", response.header("retry-after"));
            assertNull(response.header("www-authenticate"));
        }

        @ParameterizedTest
        @CsvSource({"expectation", "http", "noChecker", "missingChecker"})
        void refusesToBuild(String flaw) {
            List<ZitadelProofChecker> checkers = switch (flaw) {
                case "noChecker" -> List.of();
                case "missingChecker" -> Arrays.asList((ZitadelProofChecker) null);
                default -> List.of(checker);
            };
            // Java refuses a plain http address already when the ZitadelResourceUrl is made.
            assertThrows(ZitadelAuthException.class, () -> new ZitadelRejectGuard(parts,
                    new ZitadelRejectOptions(null, flaw.equals("expectation") ? null : expectation,
                            flaw.equals("http") ? ZitadelResourceUrl.of("http://orders.example.com") : api,
                            checkers, false)));
        }

        @Test
        void refusesARoleGuardOfAnApiToRedirect() {
            var guards = new ZitadelGuards(new ZitadelGuardParts(null, new ZitadelV4Dialect(), null,
                    parts.verifier(), new ZitadelPermissions(List.of(new com.zitadel.auth.permission
                            .ZitadelScopeDecider())), clock, 0, null, null, null, null));
            var guard = guards.scope(ZitadelScope.of("a"),
                    new ZitadelRejectOptions(null, expectation, api, List.of(checker), false));
            assertEquals(401, status(guard, request("bearer")));
        }
    }

    @Nested
    class AllKeepsTheHeadersOfEveryGuard {
        private ZitadelGuard adding(String name) {
            return (request, context) -> new ZitadelProceed(null, null, Map.of(name, "1"));
        }

        @Test
        void addsTheHeadersOfBothGuards() {
            var result = new ZitadelAllGuards(adding("dpop-nonce"), adding("x-other")).decide(get());
            assertEquals(Map.of("dpop-nonce", "1", "x-other", "1"), ((ZitadelProceed) result).headers());
        }

        @Test
        void addsTheHeadersOfAGuardThatIsUsedAgainOnce() {
            ZitadelGuard first = (request, context) -> new ZitadelProceed(principal("a"), null,
                    Map.of("dpop-nonce", "n"));
            var all = new ZitadelAllGuards(first,
                    auth().guards().stepUp(new ZitadelAssurance(true, null, null), first));
            assertEquals("n", ((ZitadelProceed) all.decide(get())).headers().get("dpop-nonce"));
        }
    }

    @Nested
    class GuardOptionsThatTheGuardDoesNotUseAreRefused {
        private final ZitadelScope scope = ZitadelScope.of("orders:read");

        // Java types the other options, so that these are the only ones that a caller can give in vain.
        @ParameterizedTest
        @CsvSource({"signIn,login", "problemDetails,role", "problemDetails,scope"})
        void refuses(String field, String guard) {
            var guards = auth().guards();
            var details = new ZitadelRejectOptions(null, null, null, null, true);
            Executable build = switch (guard) {
                case "login" -> () -> guards.login(ZitadelSignInOptions.none());
                case "role" -> () -> guards.role(ADMIN, details, null);
                default -> () -> guards.scope(scope, details);
            };
            var refused = assertThrows(ZitadelAuthException.class, build);
            assertEquals(ZitadelErrorCode.CONFIG_INVALID, refused.code());
            assertTrue(refused.getMessage().contains(field), refused.getMessage());
        }

        @Test
        void keepsTheOptionsThatAGuardUses() {
            var guards = auth().guards();
            guards.role(ADMIN, new ZitadelRejectOptions(List.of(ZitadelPrincipalKind.USER), null, null, null,
                    false), ZitadelTeamId.of("t"));
            guards.reject(new ZitadelRejectOptions(null, null, null, null, true));
        }
    }
}
