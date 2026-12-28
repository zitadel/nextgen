package com.zitadel.auth.config;

import static org.junit.jupiter.api.Assertions.*;

import com.zitadel.auth.Vectors;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.internal.Json;
import java.util.Map;
import org.junit.jupiter.api.Test;

class ConfigTest {
    private static ZitadelSignInOptions signIn(Map<String, Object> options) {
        return new ZitadelSignInOptions(Vectors.text(options.get("accountName")),
                Vectors.text(options.get("flowPurpose")), Vectors.text(options.get("teamId")));
    }

    @Test
    void checksTheSharedLoginPaths() {
        var paths = Vectors.map(Vectors.file("hosted").get("loginPaths"));
        for (var one : com.zitadel.auth.Vectors.cases("hosted", "loginPaths.valid")) {
            String path = one.text();
            assertTrue(ZitadelAuthConfig.localPath(path), path);
            one.passed();
        }
        for (var one : com.zitadel.auth.Vectors.cases("hosted", "loginPaths.invalid")) {
            String path = one.text();
            assertFalse(ZitadelAuthConfig.localPath(path), path);
            one.passed();
        }
    }

    @Test
    void checksTheSharedSignInOptions() {
        var options = Vectors.map(Vectors.file("hosted").get("signInOptions"));
        for (var one : com.zitadel.auth.Vectors.cases("hosted", "signInOptions.valid")) {
            Map<String, Object> c = one.map();
            var options1 = signIn(c);
            assertDoesNotThrow(options1::check, c.toString());
            one.passed();
        }
        for (var one : com.zitadel.auth.Vectors.cases("hosted", "signInOptions.invalid")) {
            Map<String, Object> c = one.map();
            var options1 = signIn(c);
            assertThrows(ZitadelAuthException.class, options1::check, c.toString());
            one.passed();
        }
    }
}
