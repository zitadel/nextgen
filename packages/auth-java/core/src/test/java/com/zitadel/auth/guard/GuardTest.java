package com.zitadel.auth.guard;

import static org.junit.jupiter.api.Assertions.*;

import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelChallenge;
import com.zitadel.auth.failure.ZitadelErrorCode;
import com.zitadel.auth.identifier.ZitadelAudience;
import com.zitadel.auth.port.ZitadelHttpRequest;
import java.util.List;
import java.util.Map;
import org.junit.jupiter.api.Nested;
import org.junit.jupiter.api.Test;
import java.util.concurrent.atomic.AtomicInteger;
import com.zitadel.auth.session.ZitadelSessions;
import com.zitadel.auth.session.ZitadelUserSession;
import com.zitadel.auth.session.ZitadelUserSessionSource;
import org.junit.jupiter.params.ParameterizedTest;
import org.junit.jupiter.params.provider.CsvSource;
import org.junit.jupiter.params.provider.ValueSource;

class GuardTest {
    private static final String URL = "https://app.example.com/";

    private static ZitadelHttpRequest authorized(String header, String url) {
        return ZitadelHttpRequest.get(url).withHeader("authorization", header);
    }

    private static ZitadelRefuse refuse(int status) {
        return ZitadelRefuse.of(status, ZitadelErrorCode.PERMISSION_MISSING);
    }

    @ParameterizedTest
    @CsvSource({"403,false,403", "200,false,500", "503,true,503"})
    void writesAResult(int status, boolean problemDetails, int written) {
        var result = ZitadelRefuse.of(status, ZitadelErrorCode.TRY_AGAIN, List.of(), Map.of("x-a", "b"),
                problemDetails, null);
        var response = result.toResponse();
        assertEquals(written, response.status());
        assertEquals("b", response.header("x-a"));
        assertEquals(problemDetails, response.body().length > 0);
    }

    @Test
    void readsTheTokenOfALowerCaseScheme() {
        assertEquals("abc", ZitadelGuards.bearerToken(authorized("bearer abc", URL)).reveal());
    }

    @Test
    void refusesTheHeader() {
        for (var bad : List.of(authorized("Bearer", URL), authorized("Bearer a b", URL),
                authorized("Bearer a,b", URL))) {
            var refused = assertThrows(ZitadelAuthException.class, () -> ZitadelGuards.bearerToken(bad));
            assertEquals(ZitadelErrorCode.TOKEN_INVALID, refused.code());
        }
    }

    @Test
    void refusesATokenInTheQuery() {
        var bad = authorized("Bearer abc", URL + "?access_token=x");
        var refused = assertThrows(ZitadelAuthException.class, () -> ZitadelGuards.bearerToken(bad));
        assertEquals(ZitadelErrorCode.TOKEN_INVALID, refused.code());
    }

    @Test
    void ignoresAnotherScheme() {
        assertNull(ZitadelGuards.bearerToken(authorized("Basic abc", URL)));
    }

    private static ZitadelGuardParts nothing() {
        return new ZitadelGuardParts(null, null, null, null, null, null, 0, null, null, null, null);
    }

    @Nested
    class RejectConfiguration {
        @Test
        void refusesToBuildForServicesWithoutAnExpectation() {
            var services = new ZitadelRejectOptions(List.of(com.zitadel.auth.dialect.ZitadelPrincipalKind.SERVICE),
                    null, null, null, false);
            var error = assertThrows(ZitadelAuthException.class, () -> new ZitadelRejectGuard(nothing(), services));
            assertEquals("expectation", error.field());
        }

        @Test
        void refusesToBuild() {
            var issuer = com.zitadel.auth.identifier.ZitadelIssuer.of("https://i.example");
            var empty = new ZitadelRejectOptions(List.of(), null, null, null, false);
            assertThrows(ZitadelAuthException.class, () -> new ZitadelRejectGuard(nothing(), empty));
            assertThrows(ZitadelAuthException.class,
                    () -> new com.zitadel.auth.dialect.ZitadelExpectation(issuer, List.<ZitadelAudience>of(), null));
        }

        @Test
        void challengesACallerWithoutAVerifier() {
            var refused = (ZitadelRefuse) new ZitadelRejectGuard(nothing(), null).decide(ZitadelHttpRequest.get(URL));
            assertEquals(401, refused.status());
            assertTrue(refused.toResponse().header("www-authenticate").startsWith("Bearer"));
        }
    }

    @Test
    void writesAnEmpty403() {
        var response = refuse(403).toResponse();
        assertEquals(403, response.status());
        assertEquals("", response.text());
    }

    @Test
    void leavesTheDPoPSchemeAlone() {
        assertNull(ZitadelGuards.bearerToken(authorized("DPoP at", URL)));
    }

    @Test
    void addsThemToTheAnswerOfTheHandler() {
        ZitadelGuard adding = (request, context) -> new ZitadelProceed(null, null, Map.of("dpop-nonce", "n"));
        var result = (ZitadelProceed) new ZitadelAllGuards(adding).decide(ZitadelHttpRequest.get(URL));
        assertEquals("n", result.headers().get("dpop-nonce"));
    }

    @Test
    void writesSeveralChallengesOfARefusal() {
        var refused = ZitadelRefuse.of(401, ZitadelErrorCode.LOGIN_REQUIRED,
                List.of(ZitadelChallenge.builder().build(), ZitadelChallenge.builder().scheme("DPoP").build()),
                Map.of(), false, null);
        assertEquals("Bearer, DPoP", refused.toResponse().header("www-authenticate"));
    }

    @Nested
    class CookiesAreSecureExceptOnTheOwnMachine {
        @ParameterizedTest
        @CsvSource({
            "app.example.com,true", "localhost.evil.example,true", "10.0.0.2:8080,true", "localhost:3000,false",
            "127.0.0.1,false", "[::1]:8080,false", "app.localhost,true", "127.0.0.2,true"
        })
        void on(String host, boolean secure) {
            var request = ZitadelHttpRequest.get("http://" + host + "/");
            assertEquals(List.of(secure ? "a=1; Path=/; Secure" : "a=1; Path=/"),
                    ZitadelGuardContext.secured(request, List.of("a=1; Path=/")));
        }

        @Test
        void doesNotAddTheAttributeTwice() {
            assertEquals(List.of("a=1; secure"),
                    ZitadelGuardContext.secured(ZitadelHttpRequest.get(URL), List.of("a=1; secure")));
        }
    }

    @Test
    void doesNotGiveOneInstanceTheSessionThatAnotherOpened() {
        var first = new AtomicInteger();
        var second = new AtomicInteger();
        var one = counting(first);
        var other = counting(second);
        var context = new ZitadelGuardContext();
        var request = ZitadelHttpRequest.get(URL + "a");
        context.open(one, request);
        context.open(other, request);
        context.open(one, request);
        assertEquals(List.of(1, 1), List.of(first.get(), second.get()));
    }

    private static ZitadelSessions counting(AtomicInteger loads) {
        return new ZitadelSessions(new ZitadelUserSessionSource() {
            @Override
            public ZitadelUserSession load(ZitadelHttpRequest request) {
                loads.incrementAndGet();
                return null;
            }

            @Override
            public List<String> save(ZitadelUserSession session) {
                return List.of();
            }

            @Override
            public List<String> end(ZitadelUserSession session) {
                return List.of();
            }
        }, null, null, null, null, 10);
    }
}
