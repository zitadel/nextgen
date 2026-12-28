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
        for (String path : Json.texts(paths.get("valid"))) {
            assertTrue(ZitadelAuthConfig.localPath(path), path);
        }
        for (String path : Json.texts(paths.get("invalid"))) {
            assertFalse(ZitadelAuthConfig.localPath(path), path);
        }
    }

    @Test
    void checksTheSharedSignInOptions() {
        var options = Vectors.map(Vectors.file("hosted").get("signInOptions"));
        for (var one : Vectors.list(options.get("valid"))) {
            assertDoesNotThrow(() -> signIn(one).check(), one.toString());
        }
        for (var one : Vectors.list(options.get("invalid"))) {
            assertThrows(ZitadelAuthException.class, () -> signIn(one).check(), one.toString());
        }
    }
}
