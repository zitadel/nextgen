package com.zitadel.auth.session;

import com.zitadel.auth.config.ZitadelLifetime;
import com.zitadel.auth.credential.ZitadelAccessToken;
import com.zitadel.auth.credential.ZitadelRefreshToken;
import com.zitadel.auth.credential.ZitadelSealer;
import com.zitadel.auth.credential.ZitadelSecret;
import com.zitadel.auth.grant.ZitadelTokenSet;
import com.zitadel.auth.port.ZitadelHttpRequest;
import com.zitadel.auth.testkit.ZitadelFixedClock;
import java.util.ArrayList;
import java.util.List;
import java.util.Map;

/** Shared by the session tests. */
final class Fixtures {
    static final ZitadelLifetime LIFETIME = new ZitadelLifetime(3600, 14400);

    static ZitadelSealer sealer() {
        return new ZitadelSealer(List.of(ZitadelSecret.of("s".repeat(32))));
    }

    static ZitadelUserSession login(ZitadelFixedClock clock, String refresh) {
        return ZitadelUserSession.builder().id("s1").userId("ada").serverSessionId("z1")
                .claims(Map.of("auth_time", clock.now().getEpochSecond()))
                .tokens(new ZitadelTokenSet(ZitadelAccessToken.of("access-old"), clock.now().plusSeconds(600),
                        refresh == null ? null : ZitadelRefreshToken.of(refresh), null, List.of()))
                .createdAt(clock.now()).lastUsed(clock.now()).clock(clock).build();
    }

    /** The request of a browser that holds the cookies. */
    static ZitadelHttpRequest request(List<String> cookies) {
        var jar = new ArrayList<String>();
        for (var cookie : cookies) {
            var pair = cookie.split(";", 2)[0];
            if (!cookie.contains("Max-Age=0")) {
                jar.add(pair);
            }
        }
        var request = ZitadelHttpRequest.get("https://app.example.com/");
        return jar.isEmpty() ? request : request.withHeader("cookie", String.join("; ", jar));
    }

    static ZitadelHttpRequest holding(String... pairs) {
        return ZitadelHttpRequest.get("https://app.example.com/").withHeader("cookie", String.join("; ", pairs));
    }
}
