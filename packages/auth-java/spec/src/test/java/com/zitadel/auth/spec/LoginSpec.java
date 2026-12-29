package com.zitadel.auth.spec;

import static com.zitadel.auth.spec.Fixture.*;
import static org.junit.jupiter.api.Assertions.*;

import com.zitadel.auth.ZitadelAuthOptions;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import org.junit.jupiter.api.Test;
import com.zitadel.auth.login.ZitadelLoginStartOptions;
import com.zitadel.auth.login.ZitadelLoopbackLogin;
import java.net.URI;
import java.net.http.HttpClient;
import java.net.http.HttpRequest;
import java.net.http.HttpResponse;
import java.time.Duration;

class LoginSpec {
    @Test
    void sendsTheBrowserToTheLoginServerWithPKCE() {
        var found = protect(app("zitadel")).step("GET", "/orders", null);
        assertTrue(found.header("location").contains("code_challenge_method=S256"), found.header("location"));
    }

    @Test
    void neverReturnsToAnotherSite() {
        App a = app("zitadel");
        var found = a.get("/auth/login?return_to=https://evil.example.com/");
        assertTrue(found.url().toString().startsWith(a.url), found.url().toString());
    }

    @Test
    void logsAUserWithoutASessionIn() {
        var found = protect(app("zitadel")).get("/orders");
        assertEquals(200, found.status());
        assertEquals("ada", found.body());
        assertEquals("/orders", found.url().getPath());
    }

    @Test
    void logsACommandLineToolIn() {
        var set = new ZitadelLoopbackLogin(app("zitadel").auth.login()).login(address ->
                HttpClient.newBuilder().followRedirects(HttpClient.Redirect.NORMAL).build().sendAsync(
                        HttpRequest.newBuilder(URI.create(address)).build(), HttpResponse.BodyHandlers.discarding()),
                ZitadelLoginStartOptions.none(), Duration.ofSeconds(30));
        assertNotNull(set.accessToken());
        assertNotNull(set.idToken());
    }

    @Test
    void refusesACallbackThatNoLoginOfTheBrowserStarted() {
        App a = protect(app("zitadel"));
        String path = App.pathOf(a.callback("/orders"));
        assertEquals(400, a.send("GET", path, null, null).status());
    }

    @Test
    void refusesACallbackThatWasUsedBefore() {
        App a = protect(app("zitadel"));
        String path = App.pathOf(a.callback("/orders"));
        var cookies = java.util.Map.copyOf(a.jar);
        assertTrue(a.send("GET", path, cookies, null).status() < 400);
        assertEquals(400, a.send("GET", path, cookies, null).status());
    }

    @Test
    void refusesALoginThatTheLoginServerRefused() {
        App a = protect(app("zitadel"));
        String location = a.step("GET", "/orders", null).header("location");
        var state = java.util.regex.Pattern.compile("[?&]state=([^&]+)").matcher(location);
        assertTrue(state.find(), location);
        assertEquals(403, a.step("GET", "/auth/callback?error=access_denied&state=" + state.group(1), null).status());
    }

    @Test
    void aCommandLineToolGivesUpWithoutAnAnswer() {
        App a = app("zitadel");
        a.auth.ready();
        var error = assertThrows(ZitadelAuthException.class, () -> new ZitadelLoopbackLogin(a.auth.login())
                .login(address -> { }, ZitadelLoginStartOptions.none(), Duration.ofMillis(10)));
        assertEquals(ZitadelErrorCode.TRY_AGAIN, error.code());
    }

    @Test
    void refusesACookieThatWasChanged() {
        App a = protect(app("zitadel"));
        a.get("/orders");
        a.jar.replaceAll((name, value) -> "x" + value);
        assertEquals(302, a.send("GET", "/orders", a.jar, null).status());
    }
}
