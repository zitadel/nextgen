package com.zitadel.auth.spec;

import com.zitadel.auth.port.ZitadelQuota;
import com.zitadel.auth.port.ZitadelAddOutcome;
import static com.zitadel.auth.spec.Fixture.*;
import static org.junit.jupiter.api.Assertions.*;

import com.zitadel.auth.ZitadelAuthOptions;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import org.junit.jupiter.api.Test;
import com.zitadel.auth.credential.ZitadelSecretCredential;
import com.zitadel.auth.guard.ZitadelRefuse;
import com.zitadel.auth.identifier.ZitadelClientId;
import com.zitadel.auth.credential.ZitadelSecret;
import com.zitadel.auth.port.ZitadelCache;
import com.zitadel.auth.port.ZitadelHttpResponse;
import com.zitadel.auth.port.ZitadelMemoryCache;
import java.util.concurrent.atomic.AtomicInteger;

class DependencyInjectionSpec {
    @Test
    void theCacheOfTheApplicationIsUsed() {
        var reads = new AtomicInteger();
        var memory = new ZitadelMemoryCache();
        ZitadelCache cache = new ZitadelCache() {
            @Override
            public String get(String key) {
                reads.incrementAndGet();
                return memory.get(key);
            }

            @Override
            public void put(String key, String value, long lifeSeconds) {
                memory.put(key, value, lifeSeconds);
            }

            @Override
            public boolean addIfAbsent(String key, long lifeSeconds) {
                return memory.addIfAbsent(key, lifeSeconds);
            }

            @Override
            public ZitadelAddOutcome addWithinLimit(String key, long lifeSeconds, ZitadelQuota quota) {
                return memory.addWithinLimit(key, lifeSeconds, quota);
            }
        };
        app("zitadel", ZitadelAuthOptions.builder().cache(cache)).auth.ready();
        assertTrue(reads.get() > 0);
    }

    @Test
    void usesTheLoginHookOfTheApplication() {
        var seen = new java.util.concurrent.atomic.AtomicInteger();
        App a = protect(app("zitadel", ZitadelAuthOptions.builder().loginHooks(java.util.List.of(session -> {
            seen.incrementAndGet();
            return session;
        }))));
        assertEquals("ada", a.get("/orders").body());
        assertTrue(seen.get() > 0);
    }

    @Test
    void endsALoginThatTheHookRefuses() {
        App a = protect(app("zitadel", ZitadelAuthOptions.builder().loginHooks(java.util.List.of(session -> {
            throw new IllegalStateException("blocked");
        }))));
        String path = App.pathOf(a.callback("/orders"));
        assertTrue(a.step("GET", path, null).status() >= 400);
        assertTrue(a.jar.keySet().stream().noneMatch(name -> name.contains("session")), a.jar.keySet().toString());
    }

    @Test
    void aGuardOfTheApplicationWorksLikeABuiltInOne() {
        App a = app("zitadel");
        a.on("/closed", (request, context) -> ZitadelRefuse.of(418, ZitadelErrorCode.PERMISSION_MISSING),
                (request, context) -> ZitadelHttpResponse.of(200));
        assertEquals(418, a.get("/closed").status());
    }

    @Test
    void aServiceTokenSourceIsBuiltFromItsParts() {
        var auth = app("zitadel").auth;
        var credential = new ZitadelSecretCredential(ZitadelClientId.of("test-client"),
                ZitadelSecret.of("test-client-secret"));
        assertNotNull(auth.tokens().service(null, null, null, credential).token());
    }
}
