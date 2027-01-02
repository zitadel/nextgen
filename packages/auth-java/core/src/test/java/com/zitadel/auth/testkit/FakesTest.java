package com.zitadel.auth.testkit;

import static org.junit.jupiter.api.Assertions.*;

import com.zitadel.auth.ZitadelAuth;
import com.zitadel.auth.ZitadelAuthOptions;
import com.zitadel.auth.config.ZitadelAuthConfig;
import com.zitadel.auth.dialect.ZitadelV4Dialect;
import com.zitadel.auth.jose.ZitadelJwt;
import com.zitadel.auth.port.ZitadelHttpRequest;
import com.zitadel.auth.port.ZitadelHttpResponse;
import com.zitadel.auth.session.ZitadelUserSession;
import java.io.IOException;
import java.time.Duration;
import java.util.List;
import org.junit.jupiter.api.Test;

class FakesTest {
    private final ZitadelFixedClock clock = new ZitadelFixedClock(1_800_000_000L);
    private final ZitadelFakeIssuer issuer = new ZitadelFakeIssuer("https://issuer.example.com", clock);
    private final ZitadelAuth auth = new ZitadelAuth(ZitadelAuthConfig.builder().issuer(issuer.issuer())
            .clientId("app").redirectUrl("https://app.example.com/auth/callback")
            .secrets(ZitadelFakeUser.TEST_SECRET).lifetime(3600, 86_400).build(),
            ZitadelAuthOptions.builder().http(issuer).clock(clock).build());

    private ZitadelUserSession sessionOf(ZitadelFakeUser user) {
        return auth.sessions().load(user.request("GET", "/x", clock));
    }

    private static ZitadelHttpRequest any() {
        return ZitadelHttpRequest.get("https://a.example");
    }

    @Test
    void movesTheClock() {
        var moved = new ZitadelFixedClock(0);
        moved.advance(Duration.ofSeconds(5));
        assertEquals(5, moved.now().getEpochSecond());
    }

    @Test
    void breaksTheNextCallsAndRepeatsKnownBytes() throws IOException {
        var transport = new ZitadelScriptedTransport((request, timeout) -> ZitadelHttpResponse.of(200));
        transport.failNext(1);
        assertThrows(IOException.class, () -> transport.send(any(), Duration.ofSeconds(1)));
        assertEquals(200, transport.send(any(), Duration.ofSeconds(1)).status());
        var bytes = new byte[3];
        new ZitadelFixedRandom(new byte[] {1, 2}).nextBytes(bytes);
        assertArrayEquals(new byte[] {1, 2, 1}, bytes);
    }

    @Test
    void putsTheUserInItsRequest() {
        var session = sessionOf(ZitadelFakeUser.named("ada").inTeam("acme").withMfa());
        assertEquals("ada", session.userId().value());
        assertEquals("acme", session.team().value());
        assertEquals(List.of("mfa"), session.principal(new ZitadelV4Dialect()).amr());
    }

    @Test
    void givesAFakeUserASessionAndAToken() {
        assertEquals("fake-access-token", ZitadelFakeUser.session(clock).build().accessToken().reveal());
        var ada = ZitadelFakeUser.named("ada").withRole("admin").withScope("s");
        assertEquals("ada", sessionOf(ada.inTeam("t")).userId().value());
        var claims = ZitadelJwt.peek(issuer.token(ada.asService(), "a"));
        assertEquals("ada", claims.text("sub"));
        assertEquals("ada", claims.text("client_id"));
        assertEquals(List.of("a"), claims.texts("aud"));
        assertEquals("s", claims.text("scope"));
        assertNull(claims.get("sid"));
    }

    @Test
    void givesTheRequestOfAUser() {
        var session = sessionOf(ZitadelFakeUser.named("ada").withMfa());
        assertEquals("ada", session.userId().value());
        assertEquals(List.of("mfa"), session.claims().texts("amr"));
    }

    @Test
    void aServiceIsAPrincipalWithoutASession() {
        var service = ZitadelFakeUser.named("job").asService();
        var principal = new ZitadelV4Dialect()
                .principal(ZitadelJwt.peek(issuer.token(service, "a")));
        assertEquals("service", principal.kind().name().toLowerCase(java.util.Locale.ROOT));
        assertNull(principal.claims().get("sid"));
    }

    @Test
    void movesOnlyOnAdvance() {
        var moved = new ZitadelFixedClock(10);
        var first = moved.now();
        moved.advance(Duration.ofSeconds(60));
        assertEquals(10, first.getEpochSecond());
        assertEquals(70, moved.now().getEpochSecond());
    }

    @Test
    void repeatsTheBytes() {
        var bytes = new byte[5];
        new ZitadelFixedRandom(new byte[] {1, 2}).nextBytes(bytes);
        assertArrayEquals(new byte[] {1, 2, 1, 2, 1}, bytes);
    }

    @Test
    void failsAsAsked() throws IOException {
        var wrapped = new ZitadelScriptedTransport((request, timeout) -> ZitadelHttpResponse.of(200));
        wrapped.failNext(1);
        assertThrows(IOException.class, () -> wrapped.send(any(), Duration.ofSeconds(1)));
        assertEquals(200, wrapped.send(any(), Duration.ofSeconds(1)).status());
        var transport = new ZitadelScriptedTransport().answer(ZitadelHttpResponse.of(204));
        assertEquals(204, transport.send(any(), Duration.ofSeconds(1)).status());
        assertThrows(IOException.class, () -> transport.send(any(), Duration.ofSeconds(1)));
        assertEquals(2, transport.requests().size());
    }
}
