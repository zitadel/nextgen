package com.zitadel.auth.guard;

import static org.junit.jupiter.api.Assertions.*;

import com.zitadel.auth.Vectors;
import com.zitadel.auth.auth.ZitadelAuth;
import com.zitadel.auth.auth.ZitadelAuthOptions;
import com.zitadel.auth.config.ZitadelAuthConfig;
import com.zitadel.auth.internal.Json;
import com.zitadel.auth.port.ZitadelHttpRequest;
import com.zitadel.auth.session.ZitadelUserSessionSource;
import com.zitadel.auth.session.ZitadelUserSession;
import com.zitadel.auth.testkit.ZitadelScriptedTransport;
import java.util.List;
import org.junit.jupiter.api.Test;

class GuardTest {
    @Test
    void keepsThePendingSignInsOfTheSharedVectors() {
        var session = ZitadelUserSession.builder().id("s").userId("ada")
                .tokens(new com.zitadel.auth.grant.ZitadelTokenSet(
                        com.zitadel.auth.credential.ZitadelAccessToken.of("opaque"), null, null, null, List.of()))
                .createdAt(java.time.Instant.now()).lastUsed(java.time.Instant.now()).build();
        ZitadelUserSessionSource source = new ZitadelUserSessionSource() {
            @Override
            public ZitadelUserSession load(ZitadelHttpRequest request) {
                return session;
            }

            @Override
            public List<String> save(ZitadelUserSession value) {
                return List.of();
            }

            @Override
            public List<String> end(ZitadelUserSession value) {
                return List.of();
            }
        };
        var auth = new ZitadelAuth(
                ZitadelAuthConfig.builder().issuer("https://zitadel.example.com").clientId("app")
                        .redirectUrl("https://app.example.com/auth/callback")
                        .secrets("0123456789abcdef0123456789abcdef").lifetime(3600, 86400).build(),
                ZitadelAuthOptions.builder().http(new ZitadelScriptedTransport()).sessionSource(source).build());
        var guard = auth.guards().signedOut("/home");
        var pending = Vectors.map(Vectors.file("hosted").get("pendingSignIn"));
        for (var one : com.zitadel.auth.Vectors.cases("hosted", "pendingSignIn.pending")) {
            String query = one.text();
            var result = guard.decide(ZitadelHttpRequest.get("https://app.example.com/login?" + query));
            assertInstanceOf(ZitadelProceed.class, result, query);
            one.passed();
        }
        for (var one : com.zitadel.auth.Vectors.cases("hosted", "pendingSignIn.none")) {
            String query = one.text();
            var result = guard.decide(ZitadelHttpRequest.get("https://app.example.com/login?" + query));
            assertInstanceOf(ZitadelRedirect.class, result, query);
            one.passed();
        }
    }
}
