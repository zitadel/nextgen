package com.zitadel.auth.spec;

import com.zitadel.auth.ZitadelAuth;
import com.zitadel.auth.ZitadelAuthOptions;
import com.zitadel.auth.dialect.ZitadelV4Dialect;
import com.zitadel.auth.config.ZitadelAuthConfig;
import com.zitadel.auth.config.ZitadelLifetime;
import com.zitadel.auth.credential.ZitadelAccessToken;
import com.zitadel.auth.credential.ZitadelSealer;
import com.zitadel.auth.credential.ZitadelSecret;
import com.zitadel.auth.guard.ZitadelGuard;
import com.zitadel.auth.identifier.ZitadelResourceUrl;
import com.zitadel.auth.identifier.ZitadelSessionId;
import com.zitadel.auth.jose.ZitadelPemSigner;
import com.zitadel.auth.jose.ZitadelSigner;
import com.zitadel.auth.port.ZitadelClock;
import com.zitadel.auth.port.ZitadelHttpClient;
import com.zitadel.auth.port.ZitadelHttpResponse;
import com.zitadel.auth.port.ZitadelJdkHttp;
import com.zitadel.auth.session.ZitadelMemoryStore;
import com.zitadel.auth.session.ZitadelUserSessionRecord;
import com.zitadel.auth.session.ZitadelUserSessionStore;
import com.zitadel.auth.session.ZitadelStoredSession;
import com.zitadel.auth.session.ZitadelUserSessionSource;
import java.io.IOException;
import java.security.KeyPairGenerator;
import java.security.spec.ECGenParameterSpec;
import java.time.Instant;
import java.util.Base64;
import java.util.List;
import java.util.concurrent.atomic.AtomicInteger;

final class Fixture {
    static final ZitadelResourceUrl API = ZitadelResourceUrl.of("https://orders.example.com");
    static final ZitadelResourceUrl BILLING = ZitadelResourceUrl.of("https://billing.example.com");
    static final String SEAL = "0123456789abcdef0123456789abcdef";

    private Fixture() {
    }

    /** An application that logs in at one issuer of the mock server. */
    static App app(String issuer) {
        return app(issuer, v4());
    }

    /** The options of an application at a ZITADEL v4 issuer; a test may set another dialect after it. */
    static ZitadelAuthOptions.Builder v4() {
        return ZitadelAuthOptions.builder().dialect(new ZitadelV4Dialect());
    }

    static App app(String issuer, ZitadelAuthOptions.Builder options) {
        return new App(base -> new ZitadelAuth(ZitadelAuthConfig.builder().issuer(Mock.server() + "/" + issuer)
                .clientId("test-client").clientSecret("test-client-secret").redirectUrl(base + "/auth/callback")
                .secrets(SEAL).lifetime(900, 3600).build(), options.build()));
    }

    static ZitadelUserSessionSource stored() {
        return stored(new ZitadelMemoryStore());
    }

    static ZitadelUserSessionSource stored(ZitadelUserSessionStore store) {
        return new ZitadelStoredSession(store, new ZitadelSealer(List.of(ZitadelSecret.of(SEAL))),
                new ZitadelLifetime(3600, 7200), ZitadelClock.SYSTEM, false);
    }

    static ZitadelAccessToken serviceToken(ZitadelAuth auth) {
        return auth.tokens().service(null, API, null, null).token();
    }

    /** A new key of the application. */
    static ZitadelSigner signer() {
        try {
            KeyPairGenerator generator = KeyPairGenerator.getInstance("EC");
            generator.initialize(new ECGenParameterSpec("secp256r1"));
            String key = Base64.getMimeEncoder().encodeToString(generator.generateKeyPair().getPrivate().getEncoded());
            return new ZitadelPemSigner("-----BEGIN PRIVATE KEY-----\n" + key + "\n-----END PRIVATE KEY-----\n", "ES256",
                    com.zitadel.auth.identifier.ZitadelKeyId.of("key-1"));
        } catch (java.security.GeneralSecurityException e) {
            throw new IllegalStateException(e);
        }
    }

    /** Answers with the user of the session and their access token. */
    static App.Page whoami(ZitadelAuth auth) {
        return (request, context) -> {
            var session = context.open(auth.sessions(), request).session();
            return ZitadelHttpResponse.of(200, session.userId().value()).withHeader("x-token",
                    session.accessToken().reveal());
        };
    }

    /** A login at /orders. */
    static App protect(App app) {
        ZitadelGuard login = app.auth.guards().login();
        app.on("/orders", login, whoami(app.auth));
        return app;
    }

    static final class MovableClock implements ZitadelClock {
        private volatile long ahead;

        @Override
        public Instant now() {
            return Instant.now().plusSeconds(ahead);
        }

        void advance(long seconds) {
            ahead += seconds;
        }
    }

    /** A session store that is down when {@code down} is set. */
    static final class Outage implements ZitadelUserSessionStore {
        private final ZitadelMemoryStore memory = new ZitadelMemoryStore();
        volatile boolean down;

        private void check() {
            if (down) {
                throw new IllegalStateException("the store is down");
            }
        }

        @Override
        public void create(ZitadelUserSessionRecord record) {
            check();
            memory.create(record);
        }

        @Override
        public ZitadelUserSessionRecord read(ZitadelSessionId id) {
            check();
            return memory.read(id);
        }

        @Override
        public boolean updateIfPresent(ZitadelUserSessionRecord record) {
            check();
            return memory.updateIfPresent(record);
        }

        @Override
        public void delete(ZitadelSessionId id) {
            check();
            memory.delete(id);
        }
    }

    /** Stands between the application and the server: counts renewals and revocations, refuses, or is down. */
    static final class Faults implements ZitadelHttpClient {
        private final ZitadelHttpClient network = new ZitadelJdkHttp();
        final AtomicInteger renewals = new AtomicInteger();
        final AtomicInteger revocations = new AtomicInteger();
        final AtomicInteger tokens = new AtomicInteger();
        final AtomicInteger calls = new AtomicInteger();
        volatile boolean refuse;
        volatile boolean down;
        volatile String code = "invalid_grant";
        volatile int revokeStatus;

        @Override
        public ZitadelHttpResponse send(com.zitadel.auth.port.ZitadelHttpRequest request,
                java.time.Duration timeout) throws IOException {
            calls.incrementAndGet();
            if (down) {
                throw new IOException("the server is down");
            }
            if (request.method().equals("POST") && request.url().getPath().endsWith("/token")) {
                tokens.incrementAndGet();
                if (request.text().contains("grant_type=refresh_token")) {
                    renewals.incrementAndGet();
                }
                if (refuse) {
                    return ZitadelHttpResponse.json(400, "{\"error\":\"" + code + "\"}");
                }
            }
            if (request.method().equals("POST") && request.url().getPath().endsWith("/revoke")) {
                revocations.incrementAndGet();
                if (revokeStatus != 0) {
                    return ZitadelHttpResponse.json(revokeStatus, "{\"error\":\"unsupported_token_type\"}");
                }
            }
            return network.send(request, timeout);
        }
    }
}
