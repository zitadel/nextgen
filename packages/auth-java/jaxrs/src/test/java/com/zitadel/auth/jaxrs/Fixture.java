package com.zitadel.auth.jaxrs;

import com.zitadel.auth.auth.ZitadelAuth;
import com.zitadel.auth.auth.ZitadelAuthOptions;
import com.zitadel.auth.config.ZitadelAuthConfig;
import com.zitadel.auth.testkit.ZitadelFakeIssuer;
import com.zitadel.auth.testkit.ZitadelFixedClock;
import java.util.function.Consumer;

final class Fixture {
    final ZitadelFixedClock clock = new ZitadelFixedClock(10_000);
    final ZitadelFakeIssuer issuer = new ZitadelFakeIssuer("https://id.example.com", clock);
    final ZitadelAuth auth;

    Fixture() {
        this(options -> {
        });
    }

    Fixture(Consumer<ZitadelAuthOptions.Builder> options) {
        var builder = ZitadelAuthOptions.builder().http(issuer).clock(clock);
        options.accept(builder);
        auth = new ZitadelAuth(ZitadelAuthConfig.builder().issuer("https://id.example.com").clientId("app")
                .redirectUrl("http://127.0.0.1/auth/callback").secrets("0123456789abcdef0123456789abcdef")
                .lifetime(3600, 86400).build(), builder.build());
    }
}
