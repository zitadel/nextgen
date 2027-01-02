package com.zitadel.auth;

import static org.junit.jupiter.api.Assertions.*;

import com.zitadel.auth.config.ZitadelAuthConfig;
import com.zitadel.auth.credential.ZitadelCredential;
import com.zitadel.auth.dialect.ZitadelV5Dialect;
import org.junit.jupiter.api.Nested;
import org.junit.jupiter.api.Test;

class PartsTest {
    private static final ZitadelAuthConfig CONFIG = ZitadelAuthConfig.builder().issuer("https://issuer.example.com")
            .clientId("app").build();

    // Java has no decorator: the options replace the parts.
    @Nested
    class PartsHaveDefaultsAndADecoratorSeesThem {
        @Test
        void fillsEveryPartWithADefault() {
            var parts = ZitadelParts.create(CONFIG, ZitadelAuthOptions.none());
            assertNotNull(parts.services().cache());
            assertNotNull(parts.services().locker());
            assertNotNull(parts.credential());
            assertNotNull(parts.dialect());
        }

        @Test
        void readsTheNextgenDialectByDefault() {
            assertInstanceOf(ZitadelV5Dialect.class, ZitadelParts.create(CONFIG, ZitadelAuthOptions.none()).dialect());
        }

        @Test
        void usesThePartThatAnOptionNames() {
            ZitadelCredential credential = request -> request;
            var options = ZitadelAuthOptions.builder().credential(credential).build();
            assertSame(credential, ZitadelParts.create(CONFIG, options).credential());
        }
    }
}
