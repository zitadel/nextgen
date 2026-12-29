package com.zitadel.auth.login;

import static com.zitadel.auth.login.AuthFixture.*;
import static org.junit.jupiter.api.Assertions.*;

import com.zitadel.auth.authorize.ZitadelAuthorizeAnswer;
import com.zitadel.auth.authorize.ZitadelAuthorizeRequest;
import com.zitadel.auth.authorize.ZitadelAuthorizeStep;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import com.zitadel.auth.identifier.ZitadelProjectId;
import com.zitadel.auth.identifier.ZitadelResourceUrl;
import com.zitadel.auth.identifier.ZitadelScope;
import com.zitadel.auth.identifier.ZitadelTeamId;
import com.zitadel.auth.internal.Json;
import com.zitadel.auth.internal.Params;
import java.net.URI;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import org.junit.jupiter.api.Nested;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.params.ParameterizedTest;
import org.junit.jupiter.params.provider.CsvSource;
import org.junit.jupiter.params.provider.ValueSource;

class LoginTest {
    private static ZitadelErrorCode code(org.junit.jupiter.api.function.Executable run) {
        return assertThrows(ZitadelAuthException.class, run).code();
    }

    private static void answerWithAzp(AuthFixture f, AuthFixture.Begun begun, Object azp) {
        var claims = new LinkedHashMap<String, Object>(Map.of("aud", "app", "nonce", begun.params().get("nonce")));
        if (azp != null) {
            claims.put("azp", azp);
        }
        f.issuer.answer("/token", 200, Json.write(Map.of("access_token", "opaque", "token_type", "Bearer",
                "id_token", f.issuer.sign(claims))));
    }

    @Test
    void startsWithPkceStateNonceAndTheScopes() {
        var f = new AuthFixture();
        var begun = f.begin(ZitadelLoginStartOptions.builder().team(ZitadelTeamId.of("t1")).loginHint("a@b.c").build());
        var params = begun.params();
        assertEquals("code", params.get("response_type"));
        assertEquals("S256", params.get("code_challenge_method"));
        assertTrue(params.get("scope").startsWith("openid offline_access"), params.get("scope"));
        assertTrue(params.get("scope").contains("urn:zitadel:iam:org:id:t1"), params.get("scope"));
        assertEquals("a@b.c", params.get("login_hint"));
        assertTrue(begun.cookie().startsWith("__Host-zitadel-attempt="));
        assertFalse(begun.cookie().contains(params.get("state")));
    }

    @Test
    void finishesAndCreatesASession() {
        var f = new AuthFixture();
        var result = f.auth.login().finish(f.begin(ZitadelLoginStartOptions.to("/orders")).answer());
        assertEquals("/orders", result.returnTo());
        assertEquals("user-1", result.session().userId().value());
        assertTrue(result.cookies().stream().anyMatch(c -> c.startsWith("__Host-zitadel-session=")));
        assertTrue(f.issuer.requests().stream().anyMatch(r -> r.url().getPath().equals("/token")
                && r.text().contains("code_verifier=")));
    }

    @Test
    void takesTheUserAndTheTeamOfTheLogin() {
        var f = new AuthFixture();
        var redirect = f.auth.login().start(null, ZitadelLoginStartOptions.none());
        var params = Params.parse(URI.create(redirect.location()).getRawQuery());
        var claims = new LinkedHashMap<String, Object>(
                com.zitadel.auth.testkit.ZitadelFakeUser.named("ada").inTeam("acme").claims());
        claims.put("aud", "app");
        claims.put("nonce", params.get("nonce"));
        f.issuer.answer("/token", 200, Json.write(Map.of("access_token", "opaque",
                "token_type", "Bearer", "refresh_token", "r", "expires_in", 60, "id_token", f.issuer.sign(claims))));
        var request = com.zitadel.auth.port.ZitadelHttpRequest.get(CALLBACK + "?code=c&state=" + params.get("state"))
                .withHeader("cookie", AuthFixture.cookieOf(redirect.cookies()));
        var session = f.auth.login().finish(request).session();
        assertEquals("ada", session.userId().value());
        assertEquals("acme", session.team().value());
        assertEquals("session-of-ada", session.serverSessionId().value());
        assertNull(session.claims().text("nonce"));
        assertNotNull(session.tokens().refreshToken());
    }

    @Test
    void areTheScopesOfASessionWhoseAnswerNamesNone() {
        var f = new AuthFixture();
        var begun = f.begin(ZitadelLoginStartOptions.builder().scopes(List.of(ZitadelScope.of("orders"))).build());
        var session = f.auth.login().finish(begun.answer()).session();
        assertEquals(begun.params().get("scope"),
                session.tokens().scopes().stream().map(ZitadelScope::value).collect(java.util.stream.Collectors.joining(" ")));
    }

    @Test
    void loopback() {
        var f = new AuthFixture();
        var loopback = new ZitadelLoopbackLogin(f.auth.login());
        var none = ZitadelLoginStartOptions.none();
        var set = loopback.login(address -> {
            var asked = Params.parse(URI.create(address).getRawQuery());
            f.tokens(asked.get("nonce"));
            var back = URI.create(asked.get("redirect_uri") + "?code=c&state=" + asked.get("state"));
            java.net.http.HttpClient.newBuilder().proxy(java.net.http.HttpClient.Builder.NO_PROXY).build()
                    .sendAsync(java.net.http.HttpRequest.newBuilder(back).build(),
                            java.net.http.HttpResponse.BodyHandlers.discarding());
        }, none, java.time.Duration.ofSeconds(10));
        assertNotNull(set.accessToken());
        assertEquals(ZitadelErrorCode.TRY_AGAIN,
                code(() -> loopback.login(address -> { }, none, java.time.Duration.ofMillis(10))));
    }

    @Nested
    class FinishRefusals {
        @Test
        void usesAnAttemptOnce() {
            var f = new AuthFixture();
            var used = f.begin();
            f.auth.login().finish(used.answer());
            assertEquals(ZitadelErrorCode.CALLBACK_INVALID, code(() -> f.auth.login().finish(used.answer())));
        }

        @ParameterizedTest
        @CsvSource(delimiter = '|', value = {
            "code=c&state=wrong|CALLBACK_INVALID",
            "error=access_denied&state=STATE|LOGIN_REFUSED",
            "state=STATE|CALLBACK_INVALID",
            "code=c&state=STATE&iss=https://evil.example|ISSUER_MISMATCH"
        })
        void refusesTheAnswer(String query, ZitadelErrorCode want) {
            var f = new AuthFixture();
            var begun = f.begin();
            assertEquals(want, code(() -> f.auth.login().finish(begun.answer(query))));
            assertFalse(f.exchanged());
        }

        @Test
        void refusesAnAnswerWithoutTheAttemptCookie() {
            var f = new AuthFixture();
            var begun = f.begin();
            var bare = com.zitadel.auth.port.ZitadelHttpRequest
                    .get(CALLBACK + "?code=c&state=" + begun.params().get("state"));
            assertEquals(ZitadelErrorCode.CALLBACK_INVALID, code(() -> f.auth.login().finish(bare)));
        }

        @Test
        void refusesAnExpiredAttempt() {
            var f = new AuthFixture();
            var begun = f.begin();
            f.clock.advance(java.time.Duration.ofSeconds(601));
            assertEquals(ZitadelErrorCode.CALLBACK_INVALID, code(() -> f.auth.login().finish(begun.answer())));
        }

        @Test
        void refusesAnIdTokenWithAnotherNonce() {
            var f = new AuthFixture();
            var begun = f.begin();
            f.tokens("other");
            assertEquals(ZitadelErrorCode.TOKEN_INVALID, code(() -> f.auth.login().finish(begun.answer())));
        }

        @Test
        void refusesAnotherTeamThanTheRequestedOne() {
            var f = new AuthFixture();
            var teamed = f.begin(ZitadelLoginStartOptions.builder().team(ZitadelTeamId.of("t1")).build());
            assertEquals(ZitadelErrorCode.LOGIN_REFUSED, code(() -> f.auth.login().finish(teamed.answer())));
        }

        @Test
        void refusesACodeThatTheServerRefuses() {
            var f = new AuthFixture();
            var refused = f.begin();
            f.issuer.answer("/token", 400, "{\"error\":\"invalid_grant\"}");
            assertEquals(ZitadelErrorCode.SERVER_REFUSED, code(() -> f.auth.login().finish(refused.answer())));
        }

        @Test
        void checksAnIdTokenWhoseAzpNamesAnotherClient() {
            var f = new AuthFixture();
            var begun = f.begin();
            answerWithAzp(f, begun, "other");
            assertEquals(ZitadelErrorCode.TOKEN_INVALID, code(() -> f.auth.login().finish(begun.answer())));
        }

        @Test
        void checksAnIdTokenWhoseAzpHasNoText() {
            var f = new AuthFixture();
            var begun = f.begin();
            answerWithAzp(f, begun, 1);
            assertEquals(ZitadelErrorCode.TOKEN_INVALID, code(() -> f.auth.login().finish(begun.answer())));
        }

        @Test
        void checksAnIdTokenWhoseAzpNamesTheOwnClient() {
            var f = new AuthFixture();
            var begun = f.begin();
            answerWithAzp(f, begun, null);
            assertNotNull(f.auth.login().finish(begun.answer()));
        }
    }

    @Nested
    class HookRefuses {
        @Test
        void runsTheHooksAndKeepsTheCauseOfARefusal() {
            var cause = new IllegalStateException("blocked");
            var f = new AuthFixture(o -> o.loginHooks(List.of(session -> {
                throw cause;
            })));
            var begun = f.begin();
            var error = assertThrows(ZitadelAuthException.class, () -> f.auth.login().finish(begun.answer()));
            assertEquals(ZitadelErrorCode.LOGIN_REFUSED, error.code());
            assertSame(cause, error.getCause());
        }

        @Test
        void doesNotLetAHookChangeTheUser() {
            var g = new AuthFixture(o -> o.loginHooks(List.of(session -> session.toBuilder().userId("x").build())));
            var changed = g.begin();
            assertEquals(ZitadelErrorCode.CONFIG_INVALID, code(() -> g.auth.login().finish(changed.answer())));
        }
    }

    @Nested
    class AssuranceRefused {
        @Test
        void refusesALoginThatIsTooWeak() {
            var f = new AuthFixture();
            var begun = f.begin(ZitadelLoginStartOptions.builder()
                    .assurance(new com.zitadel.auth.authorize.ZitadelAssurance(true, null, null)).build());
            assertEquals(ZitadelErrorCode.ASSURANCE_REQUIRED, code(() -> f.auth.login().finish(begun.answer())));
        }
    }

    @Nested
    class OwnStepCannotReplaceSecurityValues {
        @Test
        void doesNotLetAnOwnStepReplaceASecurityValue() {
            var step = new ZitadelAuthorizeStep() {
                @Override
                public ZitadelAuthorizeRequest prepare(ZitadelAuthorizeRequest request) {
                    request.params().set("state", "mine");
                    return request;
                }

                @Override
                public ZitadelAuthorizeAnswer accept(ZitadelAuthorizeAnswer answer) {
                    return answer;
                }
            };
            var f = new AuthFixture(o -> o.authorizeSteps(List.of(step)));
            assertEquals(ZitadelErrorCode.CONFIG_INVALID,
                    code(() -> f.auth.login().start(null, ZitadelLoginStartOptions.none())));
        }
    }

    @Nested
    class OwnStepCannotChangeTheRequest {
        @ParameterizedTest
        @ValueSource(strings = {"scope", "request"})
        void refusesAStepThatSetsTheRequest(String name) {
            var step = new ZitadelAuthorizeStep() {
                @Override
                public ZitadelAuthorizeRequest prepare(ZitadelAuthorizeRequest request) {
                    request.params().set(name, "mine");
                    return request;
                }

                @Override
                public ZitadelAuthorizeAnswer accept(ZitadelAuthorizeAnswer answer) {
                    return answer;
                }
            };
            var f = new AuthFixture(o -> o.authorizeSteps(List.of(step)));
            assertEquals(ZitadelErrorCode.CONFIG_INVALID,
                    code(() -> f.auth.login().start(null, ZitadelLoginStartOptions.none())), name);
        }
    }

    @Test
    void finishesTheFirstLoginAfterASecondOneStarted() {
        var f = new AuthFixture();
        var first = f.begin();
        var second = f.auth.login().start(
                com.zitadel.auth.port.ZitadelHttpRequest.get(CALLBACK).withHeader("cookie", first.cookie()), null);
        f.tokens(first.params().get("nonce"));
        var request = com.zitadel.auth.port.ZitadelHttpRequest
                .get(CALLBACK + "?code=c&state=" + first.params().get("state"))
                .withHeader("cookie", AuthFixture.cookieOf(second.cookies()));
        assertNotNull(f.auth.login().finish(request));
    }

    @Nested
    class TheSessionKeepsTheResourcesOfTheLogin {
        private final ZitadelResourceUrl pay = ZitadelResourceUrl.of("https://pay.example.com");
        private final ZitadelResourceUrl calendar = ZitadelResourceUrl.of("https://calendar.example.com");
        private final Map<ZitadelResourceUrl, ZitadelProjectId> projects = Map.of(pay, ZitadelProjectId.of("287"));

        @Test
        void asksForTheAudienceOfTheProjectOfEachResource() {
            var f = new AuthFixture();
            var begun = f.begin(ZitadelLoginStartOptions.builder().resources(List.of(pay)).projects(projects).build());
            assertTrue(begun.params().get("scope").contains("project:id:287:aud"), begun.params().get("scope"));
        }

        @Test
        void refusesAProjectOfAResourceThatTheLoginDoesNotAsk() {
            var f = new AuthFixture();
            assertEquals(ZitadelErrorCode.CONFIG_INVALID, code(() -> f.auth.login().start(null,
                    ZitadelLoginStartOptions.builder().projects(projects).build())));
        }

        @Test
        void namesEveryResourceInTheCodeExchange() {
            var f = new AuthFixture();
            var begun = f.begin(ZitadelLoginStartOptions.builder().resources(List.of(pay, calendar)).projects(projects)
                    .build());
            f.auth.login().finish(begun.answer());
            var exchange = f.issuer.requests().stream().filter(r -> r.url().getPath().equals("/token")).findFirst()
                    .orElseThrow();
            assertEquals(List.of(pay.value(), calendar.value()), Params.parse(exchange.text()).all("resource"));
        }

        @Test
        void keepsTheResourcesAndTheirProjectsInTheSession() {
            var f = new AuthFixture();
            var begun = f.begin(ZitadelLoginStartOptions.builder().resources(List.of(pay, calendar)).projects(projects)
                    .build());
            var session = f.auth.login().finish(begun.answer()).session();
            assertEquals("287", session.requestedResources().get(pay).value());
            assertTrue(session.requestedResources().containsKey(calendar));
            assertNull(session.requestedResources().get(calendar));
        }
    }

    @Test
    void givesLoginRefusedWhenTheBrowserCannotBeOpened() {
        var f = new AuthFixture();
        var loopback = new ZitadelLoopbackLogin(f.auth.login());
        assertEquals(ZitadelErrorCode.LOGIN_REFUSED, code(() -> loopback.login(address -> {
            throw new IllegalStateException("no browser");
        }, ZitadelLoginStartOptions.none(), java.time.Duration.ofSeconds(10))));
    }
}
