package com.zitadel.auth.session;

import static com.zitadel.auth.session.Fixtures.*;
import static org.junit.jupiter.api.Assertions.*;

import com.zitadel.auth.credential.ZitadelSecret;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import com.zitadel.auth.identifier.ZitadelProjectId;
import com.zitadel.auth.internal.Json;
import com.zitadel.auth.port.ZitadelHttpClient;
import com.zitadel.auth.port.ZitadelHttpResponse;
import com.zitadel.auth.testkit.ZitadelFixedClock;
import java.time.Duration;
import java.util.ArrayList;
import java.util.List;
import java.util.Map;
import org.junit.jupiter.api.Test;

class MeTest {
    private static final String ME_READS =
            "{\"profile\":\"/api/v1/projects/abc/users/me\",\"userSchema\":\"/api/v1/projects/abc/users/me/schema" +
            "\",\"sessionDetails\":\"/api/v1/projects/abc/sessions/me\",\"sessions\":\"/api/v1/projects/abc/users" +
            "/me/sessions\",\"passkeys\":\"/api/v1/projects/abc/users/me/passkeys\",\"identityLinks\":\"/api/v1/p" +
            "rojects/abc/users/me/identity_links\",\"consents\":\"/api/v1/projects/abc/users/me/consents\",\"pass" +
            "wordState\":\"/api/v1/projects/abc/users/me/password\",\"accessTokens\":\"/api/v1/platform/users/me/" +
            "personal_access_tokens\",\"teams\":\"/api/v1/projects/abc/users/me/teams\"}";

    private final List<String> calls = new ArrayList<>();
    private int status = 200;

    private ZitadelHostedSession hosted() {
        ZitadelHttpClient http = (request, timeout) -> {
            var query = request.url().getRawQuery();
            calls.add(request.method() + " " + request.url().getRawPath() + (query == null ? "" : "?" + query));
            return ZitadelHttpResponse.json(status, "{}");
        };
        return new ZitadelHostedSession(ZitadelProjectId.of("abc"), ZitadelSecret.of("x"), http,
                new ZitadelFixedClock(10_000)).forServer("https://id.example.com", false, false, false,
                        Duration.ofSeconds(5));
    }

    private ZitadelMe me() {
        return hosted().me(login(new ZitadelFixedClock(10_000), null));
    }

    @Test
    void meReadCases() throws ReflectiveOperationException {
        var reads = Json.map(Json.parse(ME_READS));
        assertEquals(10, reads.size());
        var me = me();
        for (var entry : reads.entrySet()) {
            calls.clear();
            assertNotNull(ZitadelMe.class.getMethod(entry.getKey(), Map.class).invoke(me, Map.of()));
            assertEquals(List.of("GET " + entry.getValue()), calls, entry.getKey());
        }
    }

    @Test
    void meSendsTheQueryAndTheNamedProject() {
        me().sessions(Map.of("limit", "2", "project_id", "other"));
        assertEquals(List.of("GET /api/v1/projects/other/users/me/sessions?limit=2"), calls);
    }

    @Test
    void meFailsWhenTheServerRefuses() {
        var me = me();
        for (var want : Map.of(401, ZitadelErrorCode.SERVER_REFUSED, 502, ZitadelErrorCode.SERVER_UNAVAILABLE)
                .entrySet()) {
            status = want.getKey();
            assertEquals(want.getValue(),
                    assertThrows(ZitadelAuthException.class, () -> me.profile(Map.of())).code());
        }
    }

    @Test
    void meNeedsASession() {
        assertNull(hosted().me(null));
    }
}
