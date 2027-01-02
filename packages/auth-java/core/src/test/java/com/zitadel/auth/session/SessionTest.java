package com.zitadel.auth.session;

import static com.zitadel.auth.session.Fixtures.*;
import static org.junit.jupiter.api.Assertions.*;

import com.zitadel.auth.credential.ZitadelPublicCredential;
import com.zitadel.auth.dialect.ZitadelV4Dialect;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import com.zitadel.auth.grant.ZitadelTokenClient;
import com.zitadel.auth.grant.ZitadelTokenRenewer;
import com.zitadel.auth.grant.ZitadelTokenSet;
import com.zitadel.auth.identifier.ZitadelClientId;
import com.zitadel.auth.identifier.ZitadelResourceUrl;
import com.zitadel.auth.identifier.ZitadelScope;
import com.zitadel.auth.identifier.ZitadelTeamId;
import com.zitadel.auth.identifier.ZitadelUserId;
import com.zitadel.auth.metadata.ZitadelServerMetadata;
import com.zitadel.auth.port.ZitadelHttpResponse;
import com.zitadel.auth.port.ZitadelServices;
import com.zitadel.auth.testkit.ZitadelFixedClock;
import java.net.URI;
import java.time.Duration;
import java.util.List;
import java.util.concurrent.Executors;
import java.util.concurrent.atomic.AtomicInteger;
import org.junit.jupiter.api.Test;

class SessionTest {
    private final ZitadelFixedClock clock = new ZitadelFixedClock(10_000);

    private final AtomicInteger tokenCalls = new AtomicInteger();

    private ZitadelTokenRenewer renewer(int status, String body) {
        var services = ZitadelServices.builder()
                .http((request, timeout) -> {
                    tokenCalls.incrementAndGet();
                    return ZitadelHttpResponse.json(status, body);
                }).clock(clock).build();
        var metadata = new ZitadelServerMetadata("https://id", null, "https://id/token", null, null, null, null, null,
                false, false, null);
        return new ZitadelTokenRenewer(new ZitadelTokenClient(() -> metadata,
                new ZitadelPublicCredential(ZitadelClientId.of("app")), services, ZitadelClientId.of("app")), sealer(),
                services);
    }

    private ZitadelCookieSession cookies() {
        return new ZitadelCookieSession(sealer(), LIFETIME, clock, true);
    }

    private ZitadelSessions sessions(ZitadelUserSessionSource source, ZitadelTokenRenewer renewer) {
        return new ZitadelSessions(source, renewer, clock, null, null, 10);
    }

    @Test
    void renewsAnExpiringTokenAndReturnsTheNewCookie() {
        var source = cookies();
        var before = login(clock, "refresh-old");
        before = before.toBuilder().tokens(new ZitadelTokenSet(before.tokens().accessToken(),
                before.tokens().expiresAt(), before.tokens().refreshToken(), null,
                List.of(ZitadelScope.of("orders:read")))).build();
        var held = source.save(before);
        clock.advance(Duration.ofMinutes(10));
        var opened = sessions(source, renewer(200, "{\"access_token\":\"access-new\",\"token_type\":\"Bearer\","
                + "\"expires_in\":600,\"refresh_token\":\"refresh-new\"}")).open(request(held));
        assertFalse(opened.cookies().isEmpty());
        assertEquals("access-new", opened.session().accessToken().reveal());
        assertEquals(List.of(ZitadelScope.of("orders:read")), opened.session().tokens().scopes(),
                "an answer without scope keeps the scopes");
    }

    @Test
    void renewsAStoredSessionOnceForParallelRequestsAndSavesIt() throws Exception {
        var store = new ZitadelMemoryStore();
        var source = new ZitadelStoredSession(store, sealer(), LIFETIME, clock, true);
        var held = source.save(login(clock, "refresh-old"));
        clock.advance(Duration.ofMinutes(10));
        var sessions = sessions(source, renewer(200, "{\"access_token\":\"access-new\",\"token_type\":\"Bearer\","
                + "\"expires_in\":600,\"refresh_token\":\"refresh-new\"}"));
        var pool = Executors.newFixedThreadPool(2);
        try {
            var first = pool.submit(() -> sessions.open(request(held)));
            var second = pool.submit(() -> sessions.open(request(held)));
            first.get();
            second.get();
        } finally {
            pool.shutdownNow();
        }
        assertEquals(1, tokenCalls.get());
        assertEquals("refresh-new", sessions.load(request(held)).tokens().refreshToken().reveal());
    }

    @Test
    void neverDeletesTheCookieAfterARefusalSecondsLaterGivesTheCode() {
        var source = cookies();
        var held = source.save(login(clock, "refresh-old"));
        var sessions = sessions(source, renewer(400, "{\"error\":\"invalid_request\"}"));
        record Step(long seconds, boolean found, ZitadelErrorCode code) {
        }
        long at = 0;
        for (var step : List.of(new Step(599, true, null), new Step(601, true, ZitadelErrorCode.TRY_AGAIN),
                new Step(720, true, ZitadelErrorCode.LOGIN_REQUIRED))) {
            clock.advance(Duration.ofSeconds(step.seconds() - at));
            at = step.seconds();
            var opened = sessions.open(request(held));
            assertTrue(opened.cookies().isEmpty(), "no cookie after a refused renewal");
            assertTrue(sessions.save(opened.session()).isEmpty());
            if (step.code() == null) {
                assertEquals("access-old", opened.session().accessToken().reveal());
            } else {
                var session = opened.session();
                assertEquals(step.code(),
                        assertThrows(ZitadelAuthException.class, session::accessToken).code());
            }
        }
    }

    @Test
    void clearsTheCookieOfAnExpiredSession() {
        var held = cookies().save(login(clock, "r"));
        var later = new ZitadelFixedClock(10_000 + 3600);
        var opened = new ZitadelSessions(new ZitadelCookieSession(sealer(), LIFETIME, later, true), null, later,
                null, null, 10).open(request(held));
        assertNull(opened.session());
        assertEquals(10, opened.cookies().size());
        assertEquals("__Host-zitadel-session=; Path=/; Max-Age=0; HttpOnly; SameSite=Lax; Secure",
                opened.cookies().get(0));
    }

    @Test
    void endsALoginWithoutARefreshTokenWithItsToken() {
        var expired = login(clock, null).toBuilder().tokens(new ZitadelTokenSet(
                com.zitadel.auth.credential.ZitadelAccessToken.of("access-old"), clock.now(), null, null,
                List.of())).build();
        var held = cookies().save(expired);
        assertNull(sessions(cookies(), null).open(request(held)).session());
    }

    @Test
    void endsAStoredSessionAfterARefusal() {
        var store = new ZitadelMemoryStore();
        var source = new ZitadelStoredSession(store, sealer(), LIFETIME, clock, true);
        var held = source.save(login(clock, "refresh-old"));
        clock.advance(Duration.ofMinutes(10));
        var sessions = sessions(source, renewer(400, "{\"error\":\"invalid_grant\"}"));
        var error = assertThrows(ZitadelAuthException.class, () -> sessions.open(request(held)));
        assertEquals(ZitadelErrorCode.RENEWAL_REFUSED, error.code());
        assertNull(store.read(com.zitadel.auth.identifier.ZitadelSessionId.of("s1")), "not deleted");
    }

    @Test
    void keepsTheSessionWhenTheServerIsDown() {
        var source = cookies();
        var held = source.save(login(clock, "refresh-old"));
        clock.advance(Duration.ofSeconds(601));
        var opened = sessions(source, renewer(503, "{\"error\":\"unavailable\"}")).open(request(held));
        assertNotNull(opened.session());
        var error = assertThrows(ZitadelAuthException.class, () -> opened.session().accessToken());
        assertEquals(ZitadelErrorCode.SERVER_UNAVAILABLE, error.code());
    }

    @Test
    void doesNotWriteTheOldTokensBackWhenTheServerIsDown() {
        var store = new ZitadelMemoryStore();
        var source = new ZitadelStoredSession(store, sealer(), LIFETIME, clock, true);
        var held = source.save(login(clock, "refresh-old"));
        clock.advance(Duration.ofSeconds(601));
        var id = com.zitadel.auth.identifier.ZitadelSessionId.of("s1");
        String stored = store.read(id).data();
        var opened = sessions(source, renewer(503, "{\"error\":\"unavailable\"}")).open(request(held));
        assertNotNull(opened.session());
        assertEquals(stored, store.read(id).data(), "the record of the store is not written");
    }

    @Test
    void doesNotRenewOnLoadSoThatNoCookieIsLost() {
        var source = cookies();
        var held = source.save(login(clock, "refresh-old"));
        clock.advance(Duration.ofSeconds(599));
        var loaded = sessions(source, renewer(200, "{\"access_token\":\"access-new\",\"token_type\":\"Bearer\","
                + "\"expires_in\":600,\"refresh_token\":\"refresh-new\"}")).load(request(held));
        assertEquals("access-old", loaded.accessToken().reveal());
        assertEquals(0, tokenCalls.get());
    }

    @Test
    void givesTheTokenUntilItExpiresThenTryAgain() {
        var session = login(clock, "r");
        assertEquals("access-old", session.accessToken().reveal());
        clock.advance(Duration.ofSeconds(3600));
        assertEquals(ZitadelErrorCode.TRY_AGAIN, assertThrows(ZitadelAuthException.class, session::accessToken).code());
    }

    @Test
    void needsALoginForAResourceThatItHasNoTokenFor() {
        var session = login(clock, "r");
        var error = assertThrows(ZitadelAuthException.class,
                () -> session.accessTokenFor(ZitadelResourceUrl.of("https://a")));
        assertEquals(ZitadelErrorCode.LOGIN_REQUIRED, error.code());
    }

    @Test
    void switchesOnlyToTheActiveTeamWithoutANewLogin() {
        var to = URI.create("/auth/login?team=b");
        var sessions = new ZitadelSessions(cookies(), null, clock, (team, origin) -> to, null, 10);
        var session = login(clock, "r").toBuilder().team(ZitadelTeamId.of("a")).build();
        assertSame(session, sessions.switchTeam(session, ZitadelTeamId.of("a")));
        var error = assertThrows(ZitadelAuthException.class,
                () -> sessions.switchTeam(session, ZitadelTeamId.of("b")));
        assertEquals(ZitadelErrorCode.LOGIN_REQUIRED, error.code());
        assertEquals(to, error.loginUrl());
    }

    @Test
    void describesTheCaller() {
        var session = login(clock, "r").toBuilder().amr(List.of("mfa")).actor(ZitadelUserId.of("boss")).build();
        var principal = session.principal(new ZitadelV4Dialect());
        assertEquals("ada", principal.id().value());
        assertEquals("boss", principal.actor().value());
        assertEquals(List.of("mfa"), principal.amr());
    }

    @Test
    void givesThePrincipalTheGrantedScopes() {
        var session = login(clock, "r").toBuilder().tokens(new ZitadelTokenSet(
                com.zitadel.auth.credential.ZitadelAccessToken.of("a"), null, null, null,
                List.of(ZitadelScope.of("orders:read")))).build();
        var principal = session.principal(new ZitadelV4Dialect());
        assertTrue(principal.hasScope(ZitadelScope.of("orders:read")));
        assertFalse(principal.hasScope(ZitadelScope.of("orders:write")));
    }
}
