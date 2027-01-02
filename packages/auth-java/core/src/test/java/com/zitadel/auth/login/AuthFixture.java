package com.zitadel.auth.login;

import com.zitadel.auth.ZitadelAuth;
import com.zitadel.auth.ZitadelAuthOptions;
import com.zitadel.auth.config.ZitadelAuthConfig;
import com.zitadel.auth.dialect.ZitadelV4Dialect;
import com.zitadel.auth.internal.Json;
import com.zitadel.auth.internal.Params;
import com.zitadel.auth.port.ZitadelHttpRequest;
import com.zitadel.auth.testkit.ZitadelFakeIssuer;
import com.zitadel.auth.testkit.ZitadelFixedClock;
import java.net.URI;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.function.Consumer;

final class AuthFixture {
    static final String CALLBACK = "https://app.example.com/auth/callback";

    final ZitadelFixedClock clock = new ZitadelFixedClock(10_000);
    final ZitadelFakeIssuer issuer = new ZitadelFakeIssuer("https://id.example.com", clock);
    final ZitadelAuth auth;

    AuthFixture() {
        this(o -> {
        });
    }

    AuthFixture(Consumer<ZitadelAuthOptions.Builder> options) {
        var builder = ZitadelAuthOptions.builder().http(issuer).clock(clock).dialect(new ZitadelV4Dialect());
        options.accept(builder);
        auth = new ZitadelAuth(ZitadelAuthConfig.builder().issuer("https://id.example.com").clientId("app")
                .redirectUrl(CALLBACK).secrets("0123456789abcdef0123456789abcdef").lifetime(3600, 86400).build(),
                builder.build());
    }

    /** A started login, with the token endpoint ready to answer it. */
    record Begun(ZitadelLogin.Started redirect, Params params, String cookie) {
        ZitadelHttpRequest answer(String query) {
            return ZitadelHttpRequest.get(CALLBACK + "?" + query.replace("STATE", params.get("state")))
                    .withHeader("cookie", cookie);
        }

        ZitadelHttpRequest answer() {
            return answer("code=c&state=STATE");
        }
    }

    static String cookieOf(List<String> cookies) {
        return cookies.get(0).split(";")[0];
    }

    Begun begin(ZitadelLoginStartOptions options) {
        var redirect = auth.login().start(null, options);
        var params = Params.parse(URI.create(redirect.location()).getRawQuery());
        tokens(params.get("nonce"));
        return new Begun(redirect, params, cookieOf(redirect.cookies()));
    }

    Begun begin() {
        return begin(ZitadelLoginStartOptions.none());
    }

    void tokens(String nonce) {
        Map<String, Object> claims = new LinkedHashMap<>();
        claims.put("aud", "app");
        claims.put("sid", "session-1");
        claims.put("nonce", nonce);
        issuer.answer("/token", 200, Json.write(Map.of("access_token", "opaque", "token_type", "Bearer",
                "refresh_token", "r", "expires_in", 60, "id_token", issuer.sign(claims))));
    }

    boolean exchanged() {
        return issuer.requests().stream().anyMatch(r -> r.url().getPath().equals("/token"));
    }
}
