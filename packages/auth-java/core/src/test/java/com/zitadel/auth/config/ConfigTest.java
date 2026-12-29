package com.zitadel.auth.config;

import static org.junit.jupiter.api.Assertions.*;

import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.internal.Json;
import java.util.Map;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.params.ParameterizedTest;
import org.junit.jupiter.params.provider.ValueSource;

class ConfigTest {
    private static final String LOGIN_PATHS_VALID =
            "[\"/login\",\"/auth/sign-in\",\"/login/\",\"/login?lang=de\",\"/a.b/login\"]";

    private static final String LOGIN_PATHS_INVALID =
            "[\"\",\"login\",\"//evil.example\",\"https://evil.example/login\",\"/\\\\evil.example\",\"/a//b\",\"" +
            "/../admin\",\"/a/%2e%2e/b\",\"/./login\",\"/\\tlogin\",\"/log\\nin\"]";

    private static final String SIGN_IN_OPTIONS_VALID =
            "[{},{\"accountName\":\"ada@example.com\",\"flowPurpose\":\"reauth\",\"teamId\":\"acme\"},{\"flowPurp" +
            "ose\":\"link_account\"}]";

    private static final String SIGN_IN_OPTIONS_INVALID =
            "[{\"flowPurpose\":\"other\"},{\"accountName\":\"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa" +
            "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa" +
            "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa" +
            "aaa\"},{\"accountName\":\"a\\u0000b\"},{\"accountName\":\"a\u202eb\"},{\"teamId\":\"aaaaaaaaaaaaaaaa" +
            "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa" +
            "aaaaaaaaaaaaa\"},{\"teamId\":\"a\\nb\"}]";

    private static ZitadelSignInOptions signIn(Map<String, Object> options) {
        return new ZitadelSignInOptions((String) options.get("accountName"),
                (String) options.get("flowPurpose"), (String) options.get("teamId"));
    }

    @Test
    void loginPathCases() {
        for (var one : Json.list(Json.parse(LOGIN_PATHS_VALID))) {
            String path = (String) one;
            assertTrue(ZitadelAuthConfig.localPath(path), path);
        }
        for (var one : Json.list(Json.parse(LOGIN_PATHS_INVALID))) {
            String path = (String) one;
            assertFalse(ZitadelAuthConfig.localPath(path), path);
        }
    }

    @Test
    void signInOptionCases() {
        for (var one : Json.list(Json.parse(SIGN_IN_OPTIONS_VALID))) {
            Map<String, Object> c = Json.map(one);
            var options1 = signIn(c);
            assertDoesNotThrow(options1::check, c.toString());
        }
        for (var one : Json.list(Json.parse(SIGN_IN_OPTIONS_INVALID))) {
            Map<String, Object> c = Json.map(one);
            var options1 = signIn(c);
            assertThrows(ZitadelAuthException.class, options1::check, c.toString());
        }
    }

    private static Map<String, String> full() {
        return new java.util.LinkedHashMap<>(Map.of("ZITADEL_ISSUER", "https://id.example.com", "ZITADEL_CLIENT_ID",
                "app", "ZITADEL_REDIRECT_URL", "https://app.example.com/auth/callback", "ZITADEL_SECRET",
                "a".repeat(32) + "," + "b".repeat(32), "ZITADEL_SESSION_IDLE", "60", "ZITADEL_SESSION_MAX", "120"));
    }

    private static Map<String, String> hostedEnv() {
        return new java.util.LinkedHashMap<>(Map.of("ZITADEL_URL", "https://id.example.com", "ZITADEL_PROJECT_ID",
                "abc", "ZITADEL_PROJECT_SECRET", "s"));
    }

    private static String field(org.junit.jupiter.api.function.Executable run) {
        return assertThrows(ZitadelAuthException.class, run).field();
    }

    private static ZitadelAuthConfig.Builder base() {
        return ZitadelAuthConfig.builder().issuer("https://id.example.com").clientId("app");
    }

    @Test
    void fromEnv() {
        var config = ZitadelAuthConfig.fromEnv(full());
        assertEquals(2, config.secrets().size());
        assertEquals(120, config.lifetime().maxSeconds());
        assertNull(config.clientSecret());
    }

    @Test
    void fromEnvNamesTheVariable() {
        Map.of("ZITADEL_ISSUER", "", "ZITADEL_CLIENT_ID", "", "ZITADEL_CLIENT_SECRET", "", "ZITADEL_SESSION_IDLE",
                "x", "ZITADEL_SESSION_MAX", "0", "ZITADEL_SECRET", "a,,b").forEach((name, value) -> {
                    var env = full();
                    env.put(name, value);
                    assertEquals(name, field(() -> ZitadelAuthConfig.fromEnv(env)), name);
                });
    }

    @Test
    void withDefaults() {
        var config = base().build();
        assertEquals(60, config.leeway());
        assertEquals("/", config.defaultReturnTo());
        assertNull(config.redirectUrl());
        assertEquals(0, base().leewaySeconds(0).build().leeway());
        assertEquals("issuer", field(() -> base().issuer("http://id.example.com").build()));
        assertNull(ZitadelAuthConfig.builder().issuer("https://id.example.com").build().clientId());
        assertEquals("clientId", field(() -> ZitadelAuthConfig.builder().issuer("https://id.example.com")
                .clientSecret("s").build()));
        assertEquals("clientId", field(() -> ZitadelAuthConfig.builder().issuer("https://id.example.com").build()
                .requireClientId()));
        assertEquals("leewaySeconds", field(() -> base().leewaySeconds(-1).build()));
        assertEquals("leewaySeconds", field(() -> base().leewaySeconds(301).build()));
        assertEquals(300, base().leewaySeconds(300).build().leeway());
        assertEquals("defaultReturnTo", field(() -> base().defaultReturnTo("//evil.example").build()));
    }

    @Test
    void validateWebLogin() {
        String url = "https://app.example.com/auth/callback";
        String secret = "a".repeat(32);
        assertEquals("redirectUrl", field(() -> base().secrets(secret).lifetime(60, 120).build()));
        assertEquals("secrets", field(() -> base().redirectUrl(url).lifetime(60, 120).build()));
        assertEquals("lifetime", field(() -> base().redirectUrl(url).secrets(secret).build()));
        assertEquals("lifetime.idle", field(() -> base().redirectUrl(url).secrets(secret).lifetime(0, 120).build()));
        assertEquals("lifetime.max", field(() -> base().redirectUrl(url).secrets(secret).lifetime(60, 0).build()));
    }

    @Test
    void hostedSettingsFromEnv() {
        var config = ZitadelAuthConfig.fromEnv(hostedEnv());
        assertTrue(config.hosted());
        assertEquals("https://id.example.com", config.issuer().value());
        assertEquals("abc", config.projectId().value());
        assertEquals("s", config.projectSecret().reveal());
        for (var name : java.util.List.of("ZITADEL_URL", "ZITADEL_PROJECT_SECRET")) {
            var env = hostedEnv();
            env.remove(name);
            assertEquals(name, field(() -> ZitadelAuthConfig.fromEnv(env)));
        }
    }

    @Test
    void aClientIDKeepsTheOIDCSettings() {
        var env = full();
        env.put("ZITADEL_PROJECT_ID", "abc");
        var config = ZitadelAuthConfig.fromEnv(env);
        assertFalse(config.hosted());
        assertEquals("app", config.clientId().value());
    }

    @Test
    void hostedDefaults() {
        var config = ZitadelAuthConfig.fromEnv(hostedEnv());
        assertEquals("/login", config.loginPath());
        assertEquals(java.time.Duration.ofSeconds(5), config.proxyTimeout());
        assertFalse(config.trustForwardedHeaders());
        var hosted = ZitadelAuthConfig.builder().issuer("https://id.example.com").projectId("abc");
        assertEquals("projectSecret", field(hosted::build));
        assertEquals("proxyTimeout", field(() -> hosted.projectSecret("s")
                .proxyTimeout(java.time.Duration.ofSeconds(-1)).build()));
        assertThrows(ZitadelAuthException.class,
                () -> new ZitadelSignInOptions(null, "other", null).check());
    }

    @ParameterizedTest
    @ValueSource(strings = {"ZITADEL_ISSUER", "ZITADEL_REDIRECT_URL", "ZITADEL_SECRET", "ZITADEL_SESSION_IDLE",
            "ZITADEL_SESSION_MAX"})
    void namesTheMissingVariable(String name) {
        var env = full();
        env.remove(name);
        assertEquals(name, field(() -> ZitadelAuthConfig.fromEnv(env)));
    }

    @Test
    void needsNoWebSecretWithARedirectAddress() {
        var config = ZitadelAuthConfig.builder().issuer("https://id.example.com").projectId("abc")
                .projectSecret("s").redirectUrl("https://app.example/auth/callback").build();
        assertTrue(config.hosted());
    }
}
