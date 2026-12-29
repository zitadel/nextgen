package com.zitadel.auth.spec;

import static com.zitadel.auth.spec.Fixture.*;
import static org.junit.jupiter.api.Assertions.*;

import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import com.zitadel.auth.login.ZitadelLoopbackLogin;
import java.net.URI;
import java.net.URLEncoder;
import java.net.http.HttpClient;
import java.net.http.HttpRequest;
import java.net.http.HttpResponse;
import java.nio.charset.StandardCharsets;
import org.junit.jupiter.api.Test;

class LoopbackSpec {
    private static String query(String address, String name) {
        for (String pair : URI.create(address).getQuery().split("&")) {
            if (pair.startsWith(name + "=")) {
                return pair.substring(name.length() + 1);
            }
        }
        throw new IllegalStateException(name);
    }

    @Test
    void aLoginFailsWhenNoBrowserOpens() {
        var login = new ZitadelLoopbackLogin(app("zitadel").auth.login());
        ZitadelAuthException e = assertThrows(ZitadelAuthException.class, () -> login.login(address -> {
            throw new IllegalStateException("no browser");
        }));
        assertEquals(ZitadelErrorCode.LOGIN_REFUSED, e.code());
    }

    @Test
    void aLoginThatTheServerRefusedIsReported() {
        var login = new ZitadelLoopbackLogin(app("zitadel").auth.login());
        ZitadelAuthException e = assertThrows(ZitadelAuthException.class, () -> login.login(address -> {
            String back = query(address, "redirect_uri") + "?error=access_denied&state="
                    + URLEncoder.encode(query(address, "state"), StandardCharsets.UTF_8);
            HttpClient.newHttpClient().sendAsync(HttpRequest.newBuilder(URI.create(back)).build(),
                    HttpResponse.BodyHandlers.discarding());
        }));
        assertEquals(ZitadelErrorCode.LOGIN_REFUSED, e.code());
    }
}
