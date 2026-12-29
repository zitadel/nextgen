package com.zitadel.auth.spec;

import static com.zitadel.auth.spec.Fixture.*;
import static org.junit.jupiter.api.Assertions.*;

import com.zitadel.auth.ZitadelAuthOptions;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import org.junit.jupiter.api.Test;
import java.util.Map;
import java.util.stream.IntStream;

class RefreshSpec {
    private record Expiring(App app, Faults faults) {
    }

    /** A login whose access token is due for a renewal. */
    private static Expiring expiring(ZitadelAuthOptions.Builder options) {
        var faults = new Faults();
        App a = protect(app("short", options.http(faults)));
        assertEquals("ada", a.get("/orders").body());
        return new Expiring(a, faults);
    }

    private static int orders(App a, Map<String, String> cookies) {
        return a.send("GET", "/orders", cookies, null).status();
    }

    @Test
    void renewsOnceForParallelRequests() {
        var e = expiring(ZitadelAuthOptions.builder());
        var old = Map.copyOf(e.app.jar);
        e.faults.renewals.set(0);
        var statuses = IntStream.range(0, 5).parallel().map(i -> orders(e.app, old)).boxed().toList();
        assertTrue(statuses.stream().allMatch(s -> s == 200), statuses.toString());
        assertEquals(1, e.faults.renewals.get());
    }

    @Test
    void renewsATokenThatIsDue() {
        var clock = new MovableClock();
        var e = expiring(ZitadelAuthOptions.builder().clock(clock));
        e.faults.renewals.set(0);
        clock.advance(15);
        assertEquals(200, orders(e.app, e.app.jar));
        assertEquals(1, e.faults.renewals.get());
    }

    @Test
    void keepsATokenThatIsNotDue() {
        var faults = new Faults();
        App a = protect(app("zitadel", ZitadelAuthOptions.builder().http(faults)));
        assertEquals("ada", a.get("/orders").body());
        faults.renewals.set(0);
        var before = Map.copyOf(a.jar);
        a.get("/orders");
        assertEquals(before, a.jar);
        assertEquals(0, faults.renewals.get());
    }

    @Test
    void keepsTheSessionWhenTheServerCannotBeReached() {
        var clock = new MovableClock();
        var e = expiring(ZitadelAuthOptions.builder().clock(clock));
        clock.advance(15);
        e.faults.down = true;
        assertEquals(200, orders(e.app, e.app.jar));
        e.faults.down = false;
        assertEquals("ada", e.app.get("/orders").body());
    }

    @Test
    void answers503DuringAnOutageAfterTheTokenExpired() {
        var clock = new MovableClock();
        var e = expiring(ZitadelAuthOptions.builder().clock(clock));
        e.faults.down = true;
        clock.advance(120);
        assertEquals(503, orders(e.app, e.app.jar));
    }

    @Test
    void keepsACookieSessionWhileItsRefusedTokenStillLasts() {
        var clock = new MovableClock();
        var e = expiring(ZitadelAuthOptions.builder().clock(clock));
        clock.advance(15);
        e.faults.refuse = true;
        assertEquals(200, orders(e.app, e.app.jar));
    }

    @Test
    void asksToTryAgainInTheMinuteAfterARefusedTokenExpired() {
        var clock = new MovableClock();
        var e = expiring(ZitadelAuthOptions.builder().clock(clock));
        clock.advance(25);
        e.faults.refuse = true;
        assertEquals(503, orders(e.app, e.app.jar));
    }

    @Test
    void endsACookieSessionThatCannotBeRenewedAMinuteAfterItsTokenExpired() {
        var clock = new MovableClock();
        var e = expiring(ZitadelAuthOptions.builder().clock(clock));
        e.faults.refuse = true;
        clock.advance(120);
        assertEquals(302, orders(e.app, e.app.jar));
    }

    @Test
    void aRefusedRenewalEndsAStoredSession() {
        var e = expiring(ZitadelAuthOptions.builder().sessionSource(stored()));
        e.faults.refuse = true;
        assertEquals(302, orders(e.app, e.app.jar));
    }
}
