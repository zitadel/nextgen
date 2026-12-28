package com.zitadel.auth.token;

import static org.junit.jupiter.api.Assertions.*;
import com.zitadel.auth.Vectors;
import org.junit.jupiter.api.Test;
import com.zitadel.auth.auth.ZitadelAuth;
import com.zitadel.auth.auth.ZitadelAuthOptions;
import com.zitadel.auth.config.ZitadelAuthConfig;
import com.zitadel.auth.credential.ZitadelAccessToken;
import com.zitadel.auth.credential.ZitadelRefreshToken;
import com.zitadel.auth.dialect.ZitadelV4Dialect;
import com.zitadel.auth.dialect.ZitadelV5Dialect;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.grant.ZitadelTokenRenewer;
import com.zitadel.auth.grant.ZitadelTokenSet;
import com.zitadel.auth.identifier.ZitadelProjectId;
import com.zitadel.auth.identifier.ZitadelResourceUrl;
import com.zitadel.auth.internal.Json;
import com.zitadel.auth.session.ZitadelUserSession;
import com.zitadel.auth.testkit.ZitadelFakeIssuer;
import com.zitadel.auth.testkit.ZitadelFixedClock;
import java.util.List;
import java.util.Map;

class TokenTest {
    private final ZitadelFixedClock clock = new ZitadelFixedClock(1_800_000_000L);
    private final ZitadelFakeIssuer issuer = new ZitadelFakeIssuer("https://zitadel.example.com", clock);

    private ZitadelAuth auth(boolean v5) {
        return new ZitadelAuth(ZitadelAuthConfig.builder().issuer(issuer.issuer()).clientId("app")
                .redirectUrl("https://app.example.com/auth/callback").secrets("0123456789abcdef0123456789abcdef").lifetime(3600, 86400)
                .build(), ZitadelAuthOptions.builder().http(issuer).clock(clock)
                        .dialect(v5 ? new ZitadelV5Dialect() : new ZitadelV4Dialect()).build());
    }

    private static ZitadelTokenSet set() {
        return new ZitadelTokenSet(ZitadelAccessToken.of("access"), null, ZitadelRefreshToken.of("refresh"), null,
                List.of());
    }

    @Test
    void renewsAsTheSharedVectors() {
        for (var one : com.zitadel.auth.Vectors.cases("refresh", "cases")) {
            Map<String, Object> c = one.map();
            issuer.answer("/token", (int) Vectors.number(c.get("status")), Json.write(c.get("body")));
            var auth = auth(false);
            var renewer = new ZitadelTokenRenewer(auth.tokenClient(),
                    new com.zitadel.auth.credential.ZitadelSealer(auth.config().secrets()), auth.services());
            if (c.get("error") == null) {
                assertEquals("new", renewer.renew(set()).accessToken().reveal(), Vectors.text(c.get("name")));
            } else {
                var thrown = assertThrows(ZitadelAuthException.class, () -> renewer.renew(set()),
                        Vectors.text(c.get("name")));
                assertEquals(c.get("error"), thrown.code().wire(), Vectors.text(c.get("name")));
            }
            one.passed();
        }
    }

    @Test
    void checksTheSharedAudiences() {
        for (var one : com.zitadel.auth.Vectors.cases("resources", "audience")) {
            Map<String, Object> c = one.map();
            var resource = ZitadelResourceUrl.of(Vectors.text(c.get("resource")));
            var projects = new java.util.LinkedHashMap<ZitadelResourceUrl, ZitadelProjectId>();
            projects.put(resource, c.get("project") == null ? null
                    : ZitadelProjectId.of(Vectors.text(c.get("project"))));
            var session = ZitadelUserSession.builder().id("s1").userId("ada").tokens(set())
                    .requestedResources(projects)
                    .createdAt(clock.now()).lastUsed(clock.now()).clock(clock).build();
            issuer.answer("/token", 200, Json.write(Map.of("access_token",
                    issuer.sign(Map.of("aud", c.get("aud"))), "token_type", "Bearer", "expires_in", 300)));
            var auth = auth("v5".equals(c.get("dialect")));
            boolean accepted = true;
            try {
                auth.tokens().accessTokenFor(session, resource);
            } catch (ZitadelResourceTokenException e) {
                accepted = false;
            } catch (ZitadelAuthException e) {
                assertEquals("token_invalid", e.code().wire(), Vectors.text(c.get("name")));
                accepted = false;
            }
            assertEquals(c.get("accepted"), accepted, Vectors.text(c.get("name")));
            one.passed();
        }
    }
}
