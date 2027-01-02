package com.zitadel.auth.middleware;

import static org.junit.jupiter.api.Assertions.*;

import com.zitadel.auth.ZitadelAuth;
import com.zitadel.auth.ZitadelAuthOptions;
import com.zitadel.auth.config.ZitadelAuthConfig;
import com.zitadel.auth.credential.ZitadelAccessToken;
import com.zitadel.auth.credential.ZitadelRefreshToken;
import com.zitadel.auth.dialect.ZitadelV4Dialect;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.guard.ZitadelGuard;
import com.zitadel.auth.guard.ZitadelGuardContext;
import com.zitadel.auth.guard.ZitadelProceed;
import com.zitadel.auth.guard.ZitadelRedirect;
import com.zitadel.auth.guard.ZitadelRefuse;
import com.zitadel.auth.grant.ZitadelTokenSet;
import com.zitadel.auth.identifier.ZitadelResourceUrl;
import com.zitadel.auth.internal.Params;
import com.zitadel.auth.logout.ZitadelLogoutReceiver;
import com.zitadel.auth.port.ZitadelHttpRequest;
import com.zitadel.auth.port.ZitadelHttpResponse;
import com.zitadel.auth.testkit.ZitadelFakeIssuer;
import com.zitadel.auth.testkit.ZitadelFakeUser;
import com.zitadel.auth.testkit.ZitadelFixedClock;
import java.net.URI;
import java.time.Duration;
import java.util.ArrayList;
import java.util.Collections;
import java.util.List;
import org.junit.jupiter.api.Nested;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.params.ParameterizedTest;
import org.junit.jupiter.params.provider.CsvSource;
import org.junit.jupiter.params.provider.ValueSource;

class ZitadelSessionMiddlewareTest {
    private static final String APP = "https://app.example.com";

    private final ZitadelFixedClock clock = new ZitadelFixedClock(1_800_000_000L);
    private final ZitadelFakeIssuer issuer = new ZitadelFakeIssuer("https://issuer.example.com", clock);
    private final ZitadelAuth auth = new ZitadelAuth(
            ZitadelAuthConfig.builder().issuer(issuer.issuer()).clientId("app")
                    .redirectUrl(APP + "/auth/callback").secrets(ZitadelFakeUser.TEST_SECRET).lifetime(3600, 86_400)
                    .build(),
            ZitadelAuthOptions.builder().http(issuer).clock(clock).dialect(new ZitadelV4Dialect()).build());

    private String cookie() {
        return String.join("; ", auth.sessions().save(ZitadelFakeUser.session(clock).build()).stream()
                .map(one -> one.split(";", 2)[0]).toList());
    }

    private ZitadelHttpResponse send(ZitadelHttpRequest request) {
        return auth.routes().handle(request);
    }

    private ZitadelHttpResponse get(String path) {
        return send(ZitadelHttpRequest.get(APP + "/auth" + path));
    }

    private static String query(ZitadelHttpResponse response, String name) {
        return Params.parse(URI.create(response.header("location")).getRawQuery()).get(name);
    }

    @Nested
    class RouteConfiguration {
        @ParameterizedTest
        @CsvSource({"without a handler,a", "at a path that is not below the base,/a", "at a pattern,{x}"})
        void refusesAReceiver(String flaw, String path) {
            ZitadelLogoutReceiver receiver = flaw.equals("without a handler") ? null
                    : request -> ZitadelHttpResponse.of(200);
            var error = assertThrows(ZitadelAuthException.class, () -> ZitadelRouteHandler
                    .checkReceivers(Collections.singletonMap(path, receiver)));
            assertTrue(error.getMessage().contains("logoutReceivers"), error.getMessage());
        }

        @Test
        void startsAndFinishesALogin() {
            var start = get("/login?return_to=/orders");
            assertEquals(302, start.status());
            var back = issuer.send(ZitadelHttpRequest.get(start.header("location")), Duration.ofSeconds(1));
            var done = send(ZitadelHttpRequest.get(back.header("location"))
                    .withHeader("cookie", start.headerValues("set-cookie").get(0).split(";")[0]));
            assertEquals(303, done.status());
            assertEquals("/orders", done.header("location"));
        }

        @Test
        void passesTheLoginHintOn() {
            assertEquals("a@b.c", query(get("/login?login_hint=a@b.c"), "login_hint"));
        }

        @ParameterizedTest
        @CsvSource({"https://evil.example,403", "https://app.example.com,303"})
        void logsOutOnPostFromItsOwnOriginOnly(String origin, int expected) {
            var post = ZitadelHttpRequest.of("POST", APP + "/auth/logout").withHeader("cookie", cookie())
                    .withHeader("origin", origin);
            assertEquals(expected, send(post).status());
            assertEquals(404, send(ZitadelHttpRequest.get(APP + "/auth/logout")).status());
        }

        @Test
        void refusesALogoutOfAnotherSiteOfTheSameDomain() {
            var post = ZitadelHttpRequest.of("POST", APP + "/auth/logout").withHeader("cookie", cookie())
                    .withHeader("sec-fetch-site", "same-site");
            assertEquals(403, send(post).status());
        }

        @Test
        void startsALoginForTheNamedTeam() {
            assertTrue(get("/login?team=t9").header("location").contains("urn%3Azitadel%3Aiam%3Aorg%3Aid%3At9"));
        }

        @Test
        void startsALoginForTheNamedResource() {
            var start = get("/login?resource=https%3A%2F%2Fapi.example.com");
            assertEquals("https://api.example.com", query(start, "resource"));
        }

        @ParameterizedTest
        @CsvSource({"/login?resource=nope", "/callback?state=x"})
        void answers400ToABadRequest(String path) {
            assertEquals(400, get(path).status());
        }

        @Test
        void answersARefusedLoginWith403() {
            var start = get("/login");
            var refused = send(ZitadelHttpRequest
                    .get(APP + "/auth/callback?error=access_denied&state=" + query(start, "state"))
                    .withHeader("cookie", start.headerValues("set-cookie").get(0).split(";")[0]));
            assertEquals(403, refused.status());
        }
    }

    // The handler of Java is the code of the caller after "open", so that nothing wraps its errors.
    @Nested
    class SessionMiddleware {
        @ParameterizedTest
        @ValueSource(booleans = {false, true})
        void handsTheSessionAndTheCallerToTheHandler(boolean signedIn) {
            var request = ZitadelHttpRequest.get(APP + "/");
            var opened = auth.middleware().open(signedIn ? request.withHeader("cookie", cookie()) : request);
            assertNull(opened.response());
            assertEquals(signedIn ? "user-1" : null,
                    opened.session() == null ? null : opened.session().userId().value());
            assertEquals(signedIn ? "user-1" : null,
                    opened.principal() == null ? null : opened.principal().id().value());
        }

        @Test
        void givesNoSessionToAChangingRequestFromAnotherSite() {
            var request = ZitadelHttpRequest.of("POST", APP + "/orders").withHeader("cookie", cookie())
                    .withHeader("sec-fetch-site", "cross-site");
            var opened = auth.middleware().open(request);
            assertNull(opened.session());
            assertNull(opened.principal());
        }

        @Test
        void givesTheSessionToAChangingRequestFromItsOwnSite() {
            var request = ZitadelHttpRequest.of("POST", APP + "/orders").withHeader("cookie", cookie())
                    .withHeader("sec-fetch-site", "same-origin");
            var opened = auth.middleware().open(request);
            assertEquals("user-1", opened.session().userId().value());
        }

        @Test
        void namesNoCallerAfterARefusedRenewalOfAnExpiredToken() {
            issuer.answer("/token", 400, "{\"error\":\"invalid_grant\"}");
            var user = ZitadelFakeUser.session(clock).tokens(new ZitadelTokenSet(
                    ZitadelAccessToken.of("fake-access-token"), clock.now().minusSeconds(61),
                    ZitadelRefreshToken.of("r"), null, List.of())).build();
            var cookie = String.join("; ", auth.sessions().save(user).stream()
                    .map(one -> one.split(";", 2)[0]).toList());
            var opened = auth.middleware().open(ZitadelHttpRequest.get(APP + "/").withHeader("cookie", cookie));
            assertNull(opened.principal());
            assertNotNull(opened.session());
        }

        @Test
        void handsTheTokenCallerToTheHandlerBehindAResourceGuard() {
            var request = besideATokenOfBob(cookie());
            var context = new ZitadelGuardContext();
            var guard = resource();
            context.approve(guard, guard.decide(request, context));

            var opened = auth.middleware().open(request, context);

            assertNull(opened.response());
            assertNull(opened.session());
            assertTrue(context.approved());
        }

        @Test
        void handsTheTokenCallerToTheHandlerOverASessionWithoutAPrincipal() {
            issuer.answer("/token", 400, "{\"error\":\"invalid_grant\"}");
            var user = ZitadelFakeUser.session(clock).tokens(new ZitadelTokenSet(
                    ZitadelAccessToken.of("fake-access-token"), clock.now().minusSeconds(61),
                    ZitadelRefreshToken.of("r"), null, List.of())).build();
            var request = besideATokenOfBob(String.join("; ", auth.sessions().save(user).stream()
                    .map(one -> one.split(";", 2)[0]).toList()));
            var opened = auth.middleware().open(request);

            var result = resource().decide(request, opened.context());

            assertEquals("bob", ((ZitadelProceed) result).principal().id().value());
        }

        @Test
        void refusesABadTokenNextToAGoodCookie() {
            var request = ZitadelHttpRequest.get(APP + "/orders").withHeader("cookie", cookie())
                    .withHeader("authorization", "Bearer nonsense");
            var ran = new ArrayList<String>();
            var opened = auth.middleware().open(request);
            ZitadelHttpResponse response = opened.response();
            if (response == null) {
                var result = auth.guards().login().decide(request, opened.context());
                if (result instanceof ZitadelProceed) {
                    ran.add("handler");
                    response = ZitadelHttpResponse.of(200, "ran");
                } else if (result instanceof ZitadelRedirect redirect) {
                    response = ZitadelHttpResponse.redirect(redirect.location());
                } else if (result instanceof ZitadelRefuse refuse) {
                    response = refuse.toResponse();
                }
            }
            assertEquals(List.of(), ran);
            assertNotEquals(200, response.status());
        }

        private ZitadelGuard resource() {
            return auth.resource(ZitadelResourceUrl.of(APP)).guard();
        }

        private ZitadelHttpRequest besideATokenOfBob(String cookie) {
            return ZitadelHttpRequest.get(APP + "/").withHeader("cookie", cookie)
                    .withHeader("authorization", "Bearer " + issuer.token(ZitadelFakeUser.named("bob"), APP));
        }

        @Test
        void aCookieOfTheHandlerWins() {
            var response = ZitadelHttpResponse.of(200).addHeader("set-cookie", "a=handler; Path=/");
            var out = ZitadelSessionMiddleware.withSessionCookies(response, List.of("a=session", "b=session"));
            assertEquals(List.of("a=handler; Path=/", "b=session"), out.headerValues("set-cookie"));
        }
    }

    // An application of the hosted mode behind the middleware, whose server answers each probe with the status.
    private static final class Hosted {
        final List<String> calls = new ArrayList<>();
        private final ZitadelAuth auth;

        Hosted(int status) {
            auth = new ZitadelAuth(
                    ZitadelAuthConfig.builder().issuer("https://id.example.com").projectId("abc").projectSecret("x")
                            .build(),
                    ZitadelAuthOptions.builder().http((request, timeout) -> {
                        calls.add(request.url().toString());
                        return ZitadelHttpResponse.json(status,
                                "{\"session_id\":\"s\",\"project_id\":\"abc\",\"user_id\":\"ada\"}");
                    }).build());
        }

        ZitadelHttpResponse visit(String path, String cookie, boolean guarded) {
            var request = ZitadelHttpRequest.get(APP + path).withHeader("cookie", cookie + "=tok")
                    .withHeader("accept", "text/html");
            var opened = auth.middleware().open(request);
            if (opened.response() != null) {
                return opened.response();
            }
            ZitadelHttpResponse response = ZitadelHttpResponse.of(200, "page");
            if (guarded) {
                var result = auth.guards().login().decide(request, opened.context());
                if (result instanceof ZitadelRedirect redirect) {
                    response = ZitadelHttpResponse.redirect(redirect.location());
                } else if (result instanceof ZitadelRefuse refuse) {
                    response = refuse.toResponse();
                }
            }
            return ZitadelSessionMiddleware.withSessionCookies(response, opened.context().cookies(request));
        }
    }

    @Nested
    class APublicPageRendersWithoutAVerdict {
        @Test
        void keepsTheCookie() {
            var response = new Hosted(500).visit("/", "__Host-zitadel_session_abc", false);
            assertEquals("page", response.text());
            assertEquals(List.of(), response.headerValues("set-cookie"));
        }
    }

    @Nested
    class AGuardBehindTheMiddlewareAsksOnce {
        @ParameterizedTest
        @CsvSource({"200,200,0", "401,302,1", "500,503,0"})
        void answers(int server, int expected, int cookies) {
            var app = new Hosted(server);
            var response = app.visit("/a", "__Host-zitadel_session_abc", true);
            assertEquals(expected, response.status());
            assertEquals(cookies, response.headerValues("set-cookie").size());
            assertEquals(1, app.calls.size());
            if (cookies > 0) {
                assertEquals("private, no-store", response.header("cache-control"));
            }
        }
    }

    @Nested
    class ACopiedSessionIsNotCached {
        @ParameterizedTest
        @ValueSource(booleans = {false, true})
        void setsTheCookieOnce(boolean guarded) {
            var response = new Hosted(200).visit("/", "__Host-zitadel_session", guarded);
            assertEquals(1, response.headerValues("set-cookie").size());
            assertEquals("private, no-store", response.header("cache-control"));
        }
    }

    @Nested
    class TheProxiedCallsAreNotProbed {
        @ParameterizedTest
        @ValueSource(strings = {
            "/__nextgen/api/v1/x", "/.well-known/oauth-authorization-server/__nextgen/oauth/abc", "/auth/logout"
        })
        void asksNothing(String path) {
            var app = new Hosted(200);
            app.visit(path, "__Host-zitadel_session", false);
            assertEquals(List.of(), app.calls);
        }
    }
}
