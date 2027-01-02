package com.zitadel.auth;

import static org.junit.jupiter.api.Assertions.*;

import com.zitadel.auth.authorize.ZitadelAssurance;
import com.zitadel.auth.config.ZitadelAuthConfig;
import com.zitadel.auth.credential.ZitadelAccessToken;
import com.zitadel.auth.credential.ZitadelSealer;
import com.zitadel.auth.credential.ZitadelSecret;
import com.zitadel.auth.identifier.ZitadelProjectId;
import com.zitadel.auth.session.ZitadelHostedSession;
import com.zitadel.auth.dialect.ZitadelPrincipal;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import com.zitadel.auth.guard.ZitadelGuard;
import com.zitadel.auth.guard.ZitadelGuardContext;
import com.zitadel.auth.guard.ZitadelProceed;
import com.zitadel.auth.guard.ZitadelRedirect;
import com.zitadel.auth.guard.ZitadelRefuse;
import com.zitadel.auth.identifier.ZitadelResourceUrl;
import com.zitadel.auth.identifier.ZitadelTeamId;
import com.zitadel.auth.internal.Params;
import com.zitadel.auth.login.ZitadelLoginStartOptions;
import com.zitadel.auth.metadata.ZitadelServerMetadata;
import com.zitadel.auth.permission.ZitadelAction;
import com.zitadel.auth.permission.ZitadelAnswer;
import com.zitadel.auth.permission.ZitadelDecider;
import com.zitadel.auth.permission.ZitadelObjectRef;
import com.zitadel.auth.permission.ZitadelQuestion;
import com.zitadel.auth.port.ZitadelHttpClient;
import com.zitadel.auth.port.ZitadelHttpRequest;
import com.zitadel.auth.port.ZitadelHttpResponse;
import com.zitadel.auth.testkit.ZitadelFakeIssuer;
import com.zitadel.auth.testkit.ZitadelFakeUser;
import com.zitadel.auth.session.ZitadelMemoryStore;
import com.zitadel.auth.session.ZitadelStoredSession;
import com.zitadel.auth.testkit.ZitadelFixedClock;
import java.io.IOException;
import java.lang.reflect.Method;
import java.net.URI;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.Arrays;
import java.util.ArrayList;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.Set;
import java.util.function.Function;
import java.util.function.Supplier;
import java.util.stream.Stream;
import org.junit.jupiter.api.Nested;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.params.ParameterizedTest;
import org.junit.jupiter.params.provider.CsvSource;
import org.junit.jupiter.params.provider.ValueSource;

class AuthTest {
    private static final String APP = "https://app.example.com";
    private static final ZitadelResourceUrl ADDRESS = ZitadelResourceUrl.of("https://orders.example.com");

    private final ZitadelFixedClock clock = new ZitadelFixedClock(1_800_000_000L);
    private final ZitadelFakeIssuer issuer = new ZitadelFakeIssuer("https://issuer.example.com", clock);

    private ZitadelAuthConfig.Builder web() {
        return api().redirectUrl(APP + "/auth/callback").secrets(ZitadelFakeUser.TEST_SECRET).lifetime(3600, 86_400);
    }

    private ZitadelAuthConfig.Builder api() {
        return ZitadelAuthConfig.builder().issuer(issuer.issuer()).clientId("app");
    }

    private ZitadelAuthOptions.Builder options() {
        return ZitadelAuthOptions.builder().http(issuer).clock(clock);
    }

    private ZitadelAuth auth() {
        return new ZitadelAuth(web().build(), options().build());
    }

    // The routes of an application with a protected page, and a browser with a jar.
    private final class Browser {
        final ZitadelAuth auth = auth();
        private final Map<String, String> jar = new LinkedHashMap<>();

        ZitadelHttpResponse send(ZitadelHttpRequest request) {
            if (!jar.isEmpty()) {
                request = request.withHeader("cookie", String.join("; ",
                        jar.entrySet().stream().map(e -> e.getKey() + "=" + e.getValue()).toList()));
            }
            ZitadelHttpResponse response;
            if (request.url().toString().startsWith(issuer.issuer())) {
                response = issuer.send(request, java.time.Duration.ofSeconds(1));
            } else if (request.url().getPath().equals("/orders")) {
                response = orders(auth, request);
            } else {
                response = auth.routes().handle(request);
            }
            for (String line : response.headerValues("set-cookie")) {
                String[] pair = line.split(";")[0].split("=", 2);
                if (line.matches("(?i).*max-age=0(;.*|$)")) {
                    jar.remove(pair[0]);
                } else {
                    jar.put(pair[0], pair[1]);
                }
            }
            return response;
        }

        ZitadelHttpResponse get(String url) {
            return send(ZitadelHttpRequest.get(url).withHeader("accept", "text/html"));
        }

        ZitadelHttpResponse follow(String url) {
            ZitadelHttpResponse response = get(url);
            while (response.header("location") != null) {
                response = get(URI.create(APP).resolve(response.header("location")).toString());
            }
            return response;
        }

        ZitadelHttpResponse logOut() {
            return send(ZitadelHttpRequest.of("POST", APP + "/auth/logout")
                    .withHeader("content-type", "application/x-www-form-urlencoded").withBody("return_to=%2Fbye"));
        }
    }

    private static ZitadelHttpResponse orders(ZitadelAuth auth, ZitadelHttpRequest request) {
        var context = new ZitadelGuardContext();
        var result = auth.guards().login().decide(request, context);
        ZitadelHttpResponse response = switch (result) {
            case ZitadelProceed proceed -> ZitadelHttpResponse.of(200,
                    "orders of " + proceed.session().userId().value());
            case ZitadelRedirect redirect -> {
                var out = ZitadelHttpResponse.redirect(redirect.location());
                for (String cookie : redirect.cookies()) {
                    out = out.addHeader("set-cookie", cookie);
                }
                yield out;
            }
            case ZitadelRefuse refuse -> refuse.toResponse();
        };
        for (String cookie : context.cookies(request)) {
            response = response.addHeader("set-cookie", cookie);
        }
        return response;
    }

    private static void refused(String field, org.junit.jupiter.api.function.Executable run) {
        var error = assertThrows(ZitadelAuthException.class, run);
        assertEquals(ZitadelErrorCode.CONFIG_INVALID, error.code());
        assertTrue(error.getMessage().contains(field), error.getMessage());
    }

    @Nested
    class Configuration {
        @Test
        void givesItsCacheAndClockNotItsTransport() {
            var auth = auth();
            assertNotNull(auth.services().cache());
            assertSame(clock, auth.services().clock());
            assertEquals(List.of(), Arrays.stream(ZitadelAuth.class.getMethods()).map(Method::getName)
                    .filter(name -> Set.of("http", "fetch", "timeout", "timeoutMs").contains(name)).toList());
        }

        @Test
        void makesNoCallWhenItIsBuilt() {
            auth();
            assertEquals(0, issuer.requests().size());
        }

        @Test
        void readsMetadataAndKeysWhenAsked() {
            auth().ready();
            assertEquals(List.of("/.well-known/openid-configuration", "/keys"),
                    issuer.requests().stream().map(one -> one.url().getPath()).toList());
        }

        @Test
        void refusesASecretAndACredentialTogether() {
            var config = web().clientSecret("s").build();
            var options = options().credential(request -> request).build();
            refused("credential", () -> new ZitadelAuth(config, options));
        }

        @ParameterizedTest
        @CsvSource({"https://other.example,https://a/k", "https://issuer.example.com,"})
        void refusesTheHandWrittenMetadata(String named, String keys) {
            var metadata = new ZitadelServerMetadata(named, null, "https://a/t", keys, null, null, null, null, false,
                    false, null);
            var options = options().serverMetadata(metadata).build();
            refused("serverMetadata", () -> new ZitadelAuth(web().build(), options));
        }

        @Test
        void refusesAMissingIssuer() {
            assertThrows(ZitadelAuthException.class,
                    () -> ZitadelAuthConfig.builder().issuer("").clientId("app").build());
        }

        @Test
        void refusesAPlainHttpRedirectAddress() {
            refused("redirectUrl", () -> new ZitadelAuth(web().redirectUrl("http://app.example.com/cb").build()));
        }

        @Test
        void worksAsAnApiWithoutWebSettings() {
            var auth = new ZitadelAuth(api().build(), options().build());
            refused("redirectUrl", auth::logout);
            refused("redirectUrl", () -> auth.login().start(null, ZitadelLoginStartOptions.none()));
            assertNotNull(auth.resource(ADDRESS));
        }

        @Test
        void hasNoSessionsWithoutWebSettings() {
            var auth = new ZitadelAuth(api().build(), options().build());
            refused("redirectUrl", auth::sessions);
            refused("redirectUrl", auth::middleware);
        }

        @Test
        void hasADefaultGuardWithoutWebSettings() {
            var auth = new ZitadelAuth(api().build(), options().build());
            var result = auth.defaultGuard().decide(ZitadelHttpRequest.get(APP + "/orders"));
            assertEquals(401, ((ZitadelRefuse) result).status());
        }
    }

    // Web settings with a hosted session source that answers from the given transport.
    private ZitadelAuth hostedSource(ZitadelHttpClient http) {
        var source = new ZitadelHostedSession(ZitadelProjectId.of("proj-1"), ZitadelSecret.of("p".repeat(32)), http,
                clock);
        return new ZitadelAuth(web().build(), options().sessionSource(source).build());
    }

    // An application whose settings name the hosted mode, with the given transport.
    private static ZitadelAuth hostedBy(ZitadelAuthConfig config, ZitadelHttpClient http) {
        return new ZitadelAuth(config, ZitadelAuthOptions.builder().http(http).build());
    }

    @Nested
    class LoginAndLogoutThroughTheRoutes {
        @Test
        void logsInToReachTheProtectedPage() {
            assertEquals("orders of user-1", new Browser().follow(APP + "/orders").text());
        }

        @Test
        void logsOutAtTheServerAndRevokesTheTokens() {
            var browser = new Browser();
            browser.follow(APP + "/orders");
            var out = browser.logOut();
            assertEquals(303, out.status());
            assertEquals("/logout", URI.create(out.header("location")).getPath());
            assertFalse(issuer.revoked().isEmpty());
        }

        @Test
        void returnsFromTheLogoutToTheNamedPageLoggedOut() {
            var browser = new Browser();
            browser.follow(APP + "/orders");
            var location = URI.create(browser.logOut().header("location"));
            var state = Params.encode(Params.parse(location.getRawQuery()).get("state"));
            var back = browser.get(APP + "/auth/logout/callback?state=" + state);
            assertEquals(303, back.status());
            assertEquals("/bye", back.header("location"));
            assertEquals(302, browser.get(APP + "/orders").status());
        }

        @Test
        void servesTheReservedPathAndHasNoLoginRoute() {
            List<String> seen = new ArrayList<>();
            var auth = hostedSource((request, timeout) -> {
                        seen.add(request.url().toString());
                        return ZitadelHttpResponse.of(200, "ok");
                    });
            var routes = auth.routes();
            assertEquals(200, routes.handle(ZitadelHttpRequest.get(APP + "/__nextgen/api/v1/x")).status());
            assertEquals(404, routes.handle(ZitadelHttpRequest.get(APP + "/auth/login")).status());
            assertEquals(List.of(issuer.issuer() + "/api/v1/x"), seen);
        }

        @Test
        void logsOutWithoutACallToTheEndSessionEndpoint() {
            var auth = hostedSource((request, timeout) -> ZitadelHttpResponse.json(200, request.url().getPath().endsWith("/csrf")
                            ? "{\"csrf_token\":\"c\"}"
                            : "{\"session_id\":\"s\",\"project_id\":\"proj-1\",\"user_id\":\"u\"}"));
            var request = ZitadelHttpRequest.get(APP + "/auth/logout")
                    .withHeader("cookie", "__Host-zitadel_session_proj-1=t");
            assertEquals("/", auth.logout().start(request, new com.zitadel.auth.logout.ZitadelLogoutStartOptions(null, true)).location());
        }
    }

    @Nested
    class CrossSiteLogoutIsRefused {
        @Test
        void answersACrossSiteLogoutWith403() {
            var request = ZitadelHttpRequest.of("POST", APP + "/auth/logout")
                    .withHeader("sec-fetch-site", "cross-site");
            assertEquals(403, auth().routes().handle(request).status());
        }
    }

    @Nested
    class ProtectedAPI {
        private final ZitadelAuth auth = auth();

        private ZitadelPrincipal verified() {
            var user = ZitadelFakeUser.named("ada").inTeam("acme").withRole("admin");
            var token = ZitadelAccessToken.of(issuer.token(user, ADDRESS.value()));
            return auth.tokenVerifier().verify(token, auth.resource(ADDRESS).expectation());
        }

        @Test
        void verifiesATokenOfTheApi() {
            assertEquals("ada", verified().id().value());
        }

        @Test
        void refusesAnActionThatNoDeciderAnswers() {
            var principal = verified();
            var error = assertThrows(ZitadelAuthException.class, () -> auth.canAll(principal,
                    ZitadelAction.of("view"), List.of(new ZitadelObjectRef("d", "1"))));
            assertEquals(ZitadelErrorCode.CONFIG_INVALID, error.code());
        }

        @Test
        void buildsAStepUpGuard() {
            assertNotNull(auth.guards().stepUp(new ZitadelAssurance(true, null, null)));
        }
    }

    // A caller of an application whose decider allows the object "a" only.
    private abstract class Decided {
        final ZitadelDecider decider = new ZitadelDecider() {
            @Override
            public Set<String> answers() {
                return Set.of("action");
            }

            @Override
            public List<ZitadelAnswer> decide(List<ZitadelQuestion> questions) {
                return questions.stream().map(q -> new ZitadelAnswer(q.object().id().equals("a"), null)).toList();
            }
        };
        final ZitadelAuth auth = new ZitadelAuth(web().build(), options().decider(decider).build());
        final ZitadelPrincipal principal = ZitadelFakeUser.session(clock).build().principal(auth.dialect());
        final ZitadelAction view = ZitadelAction.of("view");
        final ZitadelObjectRef a = new ZitadelObjectRef("doc", "a");
        final ZitadelObjectRef b = new ZitadelObjectRef("doc", "b");
    }

    @Nested
    class CanAnswersABoolean extends Decided {
        @Test
        void answersTrueOrFalseAndDecideGivesTheWholeAnswer() {
            assertTrue(auth.can(principal, view, a, null));
            assertFalse(auth.can(principal, view, b, null));
            assertFalse(auth.decide(principal, view, b, null).allowed());
        }
    }

    @Nested
    class CanAllIsTrueOnlyWhenEveryObjectIsAllowed extends Decided {
        @Test
        void answersFalseForOneRefusedObjectAndDecideAllKeepsTheOrder() {
            assertTrue(auth.canAll(principal, view, List.of(a)));
            assertFalse(auth.canAll(principal, view, List.of(a, b)));
            assertTrue(auth.canAll(principal, view, List.of()));
            assertEquals(List.of(true, false),
                    auth.decideAll(principal, view, List.of(a, b)).stream().map(ZitadelAnswer::allowed).toList());
        }
    }

    // An application of the hosted mode from the environment, with a server that signs ada in until the session
    // ends.
    private static final class HostedApp {
        private boolean ended;
        final ZitadelAuth auth = hostedBy(ZitadelAuthConfig.fromEnv(Map.of("ZITADEL_URL", "https://id.example.com",
                "ZITADEL_PROJECT_ID", "abc", "ZITADEL_PROJECT_SECRET", "s")), (request, timeout) -> {
                    if (ended || !"__Host-zitadel_session=tok".equals(request.header("cookie"))) {
                        return ZitadelHttpResponse.of(401);
                    }
                    if (request.method().equals("DELETE")) {
                        ended = "c".equals(request.header("x-zitadel-csrf"));
                        return ZitadelHttpResponse.of(204);
                    }
                    return ZitadelHttpResponse.json(200, request.url().getPath().endsWith("/csrf")
                            ? "{\"csrf_token\":\"c\"}"
                            : "{\"session_id\":\"s\",\"project_id\":\"abc\",\"user_id\":\"ada\"}");
                });

        static ZitadelHttpRequest request(String method, String path, String cookie) {
            return ZitadelHttpRequest.of(method, APP + path)
                    .withHeader("cookie", "__Host-zitadel_session_abc=" + cookie)
                    .withHeader("sec-fetch-site", "same-origin").withHeader("accept", "text/html");
        }

        ZitadelHttpResponse send(String method, String path, String cookie) {
            var request = request(method, path, cookie);
            return path.equals("/orders") ? orders(auth, request) : auth.routes().handle(request);
        }
    }

    @Nested
    class HostedModeFromTheEnvironment {
        @Test
        void isReadyWithoutACallAndProtectsAPage() {
            var app = new HostedApp();
            app.auth.ready();
            assertEquals("/login?next=%2Forders", app.send("GET", "/orders", "other").header("location"));
            assertEquals("orders of ada", app.send("GET", "/orders", "tok").text());
        }
    }

    @Nested
    class HostedModeHasNoOIDCRoutes {
        @ParameterizedTest
        @ValueSource(strings = {"/auth/login", "/auth/callback", "/auth/logout/callback", "/auth/backchannel-logout"})
        void servesNo(String path) {
            assertEquals(404, new HostedApp().send("GET", path, "tok").status());
        }
    }

    @Nested
    class MeNeedsTheSessionOfTheRequest {
        @Test
        void hasNoReadsWithoutOne() {
            assertNull(new HostedApp().auth.me(null));
        }
    }

    @Nested
    class AHostedLogoutEndsTheSessionThroughTheRoute {
        @Test
        void endsItAtZitadel() {
            var app = new HostedApp();
            var response = app.send("POST", "/auth/logout", "tok");
            assertEquals(303, response.status());
            assertEquals("/", response.header("location"));
            assertEquals(1, response.headerValues("set-cookie").size());
            assertEquals(302, app.send("GET", "/orders", "tok").status());
        }

        @Test
        void refusesAFormOfAnotherSite() {
            var request = ZitadelHttpRequest.of("POST", APP + "/auth/logout")
                    .withHeader("origin", "https://evil.example");
            assertEquals(403, new HostedApp().auth.routes().handle(request).status());
        }
    }

    @Nested
    class AHostedStepUpRefuses {
        @Test
        void answers401WithoutARedirect() {
            ZitadelGuard guard = new HostedApp().auth.guards().stepUp(new ZitadelAssurance(true, null, null));
            var result = guard.decide(HostedApp.request("GET", "/a", "tok"));
            assertEquals(401, ((ZitadelRefuse) result).status());
        }
    }

    @Nested
    class AHostedTeamSwitchGoesToTheLoginPage {
        @Test
        void namesTheTeam() {
            var auth = new HostedApp().auth;
            var session = auth.sessions().load(HostedApp.request("GET", "/a", "tok"));
            var error = assertThrows(ZitadelAuthException.class,
                    () -> auth.sessions().switchTeam(session, ZitadelTeamId.of("acme")));
            assertEquals(URI.create(APP + "/login?next=%2F&team_id=acme").getRawQuery(),
                    error.loginUrl().getRawQuery());
        }
    }

    @Test
    void keepsTheOldKeysUntilTheNewAddressHasAUsableSet() {
        var clock = new ZitadelFixedClock(1000);
        var issuer = new ZitadelFakeIssuer("https://issuer.example.com", clock);
        var auth = new com.zitadel.auth.ZitadelAuth(
                ZitadelAuthConfig.builder().issuer(issuer.issuer()).clientId(issuer.clientId()).build(),
                com.zitadel.auth.ZitadelAuthOptions.builder().http(issuer).clock(clock).build());
        var address = ZitadelResourceUrl.of("https://orders.example.com");
        var other = new com.zitadel.auth.jose.ZitadelPemSigner(
                com.zitadel.auth.TestKeys.pem(com.zitadel.auth.TestKeys.ec("secp256r1")), "ES256",
                com.zitadel.auth.identifier.ZitadelKeyId.of("b"));
        Supplier<Map<String, Object>> claims = () -> Map.of("iss", issuer.issuer(), "sub", "ada", "client_id", "c",
                "jti", String.valueOf(clock.now().getEpochSecond()), "aud", List.of(address.value()),
                "iat", clock.now().getEpochSecond(), "exp", clock.now().getEpochSecond() + 300);
        Supplier<String> issued = () -> issuer.sign(claims.get());
        Supplier<String> rotated = () -> new com.zitadel.auth.jose.ZitadelJwt(clock)
                .sign(claims.get(), other, Map.of("typ", "at+jwt"));
        Function<String, ZitadelPrincipal> verify = token -> auth.tokenVerifier()
                .verify(ZitadelAccessToken.of(token), auth.resource(address).expectation());
        assertEquals("ada", verify.apply(issued.get()).id().value());

        issuer.answer("/.well-known/openid-configuration", 200, com.zitadel.auth.internal.Json.write(Map.of(
                "issuer", issuer.issuer(), "token_endpoint", issuer.issuer() + "/token",
                "jwks_uri", issuer.issuer() + "/moved")));
        issuer.answer("/moved", 500, "{}");
        clock.advance(java.time.Duration.ofSeconds(3601));
        var down = assertThrows(ZitadelAuthException.class, () -> verify.apply(rotated.get()));
        assertEquals(ZitadelErrorCode.SERVER_UNAVAILABLE, down.code());
        assertEquals("ada", verify.apply(issued.get()).id().value());

        var jwk = new LinkedHashMap<>(other.publicKey().jwk());
        jwk.put("kid", "b");
        issuer.answer("/moved", 200, com.zitadel.auth.internal.Json.write(Map.of("keys", List.of(jwk))));
        clock.advance(java.time.Duration.ofSeconds(31));
        assertEquals("ada", verify.apply(rotated.get()).id().value());
        assertThrows(ZitadelAuthException.class, () -> verify.apply(issued.get()));
    }

    @Nested
    class SharedNames {
        private static final List<String> ERROR_CODES = List.of("assurance_required", "callback_invalid",
                "config_invalid", "credential_failed", "issuer_mismatch", "issuer_not_allowed", "login_refused",
                "login_required", "permission_missing", "proof_invalid", "proof_limit_reached", "proof_repeated",
                "renewal_refused", "server_refused", "server_unavailable", "session_too_large", "store_unavailable",
                "token_expired", "token_invalid", "try_again", "webhook_invalid");
        private static final List<String> ENVIRONMENT = List.of("ZITADEL_ISSUER", "ZITADEL_CLIENT_ID",
                "ZITADEL_CLIENT_SECRET", "ZITADEL_REDIRECT_URL", "ZITADEL_SECRET", "ZITADEL_SESSION_IDLE",
                "ZITADEL_SESSION_MAX", "ZITADEL_URL", "ZITADEL_PROJECT_ID", "ZITADEL_PROJECT_SECRET");
        private static final List<String> SETTINGS = List.of("issuer", "clientId", "clientSecret", "redirectUrl",
                "secrets", "lifetime", "scopes", "defaultReturnTo", "leewaySeconds", "timeout", "mfaAcrValues",
                "projectId", "projectSecret", "loginPath", "signIn", "trustForwardedHeaders", "proxyTimeout");
        private static final List<String> CACHE_KEYS = List.of("zitadel:keys:", "zitadel:metadata:",
                "zitadel:token:", "zitadel:renewal:", "zitadel:introspection:", "zitadel:attempt:",
                "zitadel:replay:", "zitadel:mcp:", "zitadel:mcp:question:");

        private static String source() throws IOException {
            try (Stream<Path> files = Files.walk(Path.of("src/main/java"))) {
                StringBuilder text = new StringBuilder();
                for (Path file : files.filter(f -> f.toString().endsWith(".java")).sorted().toList()) {
                    text.append(Files.readString(file)).append('\n');
                }
                return text.toString();
            }
        }

        @Test
        void hasTheSameErrorCodes() {
            var wires = Arrays.stream(ZitadelErrorCode.values()).map(ZitadelErrorCode::wire).sorted().toList();
            assertEquals(ERROR_CODES.stream().sorted().toList(), wires);
        }

        @Test
        void readsTheSameVariables() throws IOException {
            var source = source();
            for (String name : ENVIRONMENT) {
                assertTrue(source.contains("\"" + name + "\""), name);
            }
        }

        @Test
        void hasTheSameSettings() throws IOException {
            var source = Files.readString(Path.of("src/main/java/com/zitadel/auth/config/ZitadelAuthConfig.java"))
                    + Files.readString(Path.of("src/main/java/com/zitadel/auth/ZitadelAuthOptions.java"));
            for (String name : SETTINGS) {
                assertTrue(source.contains(" " + name + "("), name);
            }
        }

        @ParameterizedTest(name = "serves the route {0}")
        @CsvSource({
                "/auth/login,GET,302",
                "/auth/callback,GET,400",
                "/auth/logout,POST,303",
                "/auth/logout/callback,GET,400",
                "/auth/backchannel-logout,POST,400",
        })
        void servesTheRoute(String path, String method, int status) {
            var config = web().build();
            var sessions = new ZitadelStoredSession(new ZitadelMemoryStore(), new ZitadelSealer(config.secrets()),
                    config.lifetime(), clock, true);
            var auth = new ZitadelAuth(config, options().sessionSource(sessions).build());
            assertEquals(status, auth.routes().handle(ZitadelHttpRequest.of(method, APP + path)).status());
        }

        @Test
        void splitsTheSessionCookieInTheSameWay() throws IOException {
            assertTrue(source().contains("4000"));
        }

        @Test
        void namesTheCookiesTheSame() throws IOException {
            var source = source();
            for (String name : List.of("zitadel-session", "zitadel-attempt", "zitadel-logout")) {
                assertTrue(source.contains("\"" + name + "\""), name);
            }
        }

        @Test
        void usesTheSameCacheKeys() throws IOException {
            var source = source();
            for (String prefix : CACHE_KEYS) {
                assertTrue(source.contains(prefix), prefix);
            }
        }
    }
}
