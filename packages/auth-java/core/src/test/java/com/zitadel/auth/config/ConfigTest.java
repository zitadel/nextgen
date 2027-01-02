package com.zitadel.auth.config;

import static org.junit.jupiter.api.Assertions.*;

import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.internal.Json;
import java.util.HashMap;
import java.util.List;
import java.util.Map;
import org.junit.jupiter.api.Nested;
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

    private static final String ISSUER = "https://id.example.com";
    private static final String REDIRECT = "https://app.example.com/auth/callback";
    private static final String SECRET = "a".repeat(32);

    private static Map<String, String> full() {
        return new HashMap<>(Map.of("ZITADEL_ISSUER", ISSUER, "ZITADEL_CLIENT_ID", "app", "ZITADEL_REDIRECT_URL",
                REDIRECT, "ZITADEL_SECRET", SECRET + "," + "b".repeat(32), "ZITADEL_SESSION_IDLE", "60",
                "ZITADEL_SESSION_MAX", "120"));
    }

    private static Map<String, String> hostedEnv() {
        return new HashMap<>(Map.of("ZITADEL_URL", ISSUER, "ZITADEL_PROJECT_ID", "abc", "ZITADEL_PROJECT_SECRET", "s"));
    }

    private static String field(org.junit.jupiter.api.function.Executable run) {
        return assertThrows(ZitadelAuthException.class, run).field();
    }

    private static ZitadelAuthConfig.Builder base() {
        return ZitadelAuthConfig.builder().issuer(ISSUER).clientId("app");
    }

    private static ZitadelAuthConfig.Builder web() {
        return base().redirectUrl(REDIRECT).secrets(SECRET).lifetime(60, 120);
    }

    @Test
    void readsEveryVariable() {
        var config = ZitadelAuthConfig.fromEnv(full());
        assertEquals(new ZitadelLifetime(60, 120), config.lifetime());
        assertEquals(2, config.secrets().size());
        assertNull(config.clientSecret());
    }

    @Test
    void needsNoClientIDToCheckTokens() {
        assertNull(ZitadelAuthConfig.fromEnv(Map.of("ZITADEL_ISSUER", ISSUER)).clientId());
    }

    @Test
    void needsOnlyTwoVariablesWithoutWebLogin() {
        assertNull(ZitadelAuthConfig.fromEnv(Map.of("ZITADEL_ISSUER", ISSUER, "ZITADEL_CLIENT_ID", "c"))
                .redirectUrl());
    }

    @Test
    void refusesASecretThatIsSetButEmpty() {
        var env = full();
        env.put("ZITADEL_CLIENT_SECRET", "");
        assertEquals("ZITADEL_CLIENT_SECRET", field(() -> ZitadelAuthConfig.fromEnv(env)));
    }

    @Test
    void namesTheWrongVariableSetTo() {
        for (var wrong : List.of(Map.entry("ZITADEL_ISSUER", ""), Map.entry("ZITADEL_CLIENT_ID", ""),
                Map.entry("ZITADEL_SESSION_IDLE", "x"), Map.entry("ZITADEL_SESSION_MAX", "0"),
                Map.entry("ZITADEL_SECRET", "a,,b"))) {
            var env = full();
            env.put(wrong.getKey(), wrong.getValue());
            assertEquals(wrong.getKey(), field(() -> ZitadelAuthConfig.fromEnv(env)));
        }
    }

    @Nested
    class WithDefaults {
        @Test
        void fillsTheLeewayAndTheReturnAddress() {
            var config = base().build();
            assertEquals(60, config.leeway());
            assertEquals("/", config.defaultReturnTo());
            assertNull(config.redirectUrl());
        }

        @Test
        void keepsALeewayOf0() {
            assertEquals(0, base().leewaySeconds(0).build().leeway());
        }

        @Test
        void keepsALeewayOf5Minutes() {
            assertEquals(300, base().leewaySeconds(300).build().leeway());
        }

        @Test
        void refusesWebSettingsWithoutAClientID() {
            assertEquals("clientId", field(() -> ZitadelAuthConfig.builder().issuer(ISSUER).redirectUrl(REDIRECT)
                    .secrets(SECRET).lifetime(60, 120).build()));
        }

        @Test
        void refusesAWrongField() {
            assertEquals("issuer", field(() -> ZitadelAuthConfig.builder().issuer("http://id.example.com")
                    .clientId("app").build()));
            assertEquals("clientId", field(() -> ZitadelAuthConfig.builder().issuer(ISSUER).clientId("").build()));
            assertEquals("defaultReturnTo", field(() -> base().defaultReturnTo("//evil.example").build()));
            assertEquals("leewaySeconds", field(() -> base().leewaySeconds(-1).build()));
            assertEquals("leewaySeconds", field(() -> base().leewaySeconds(301).build()));
        }
    }

    @Nested
    class ValidateWebLogin {
        @Test
        void acceptsCompleteWebSettings() {
            assertDoesNotThrow(() -> web().build());
        }

        @Test
        void refusesAWrongField() {
            assertEquals("redirectUrl", field(() -> base().redirectUrl("http://app.example/cb").secrets(SECRET)
                    .lifetime(60, 120).build()));
            assertEquals("secrets", field(() -> web().secrets("short").build()));
            assertEquals("lifetime.max", field(() -> web().lifetime(10, 5).build()));
        }

        @Test
        void refusesAMissingField() {
            assertEquals("redirectUrl", field(() -> base().secrets(SECRET).lifetime(60, 120).build()));
            assertEquals("secrets", field(() -> base().redirectUrl(REDIRECT).lifetime(60, 120).build()));
            assertEquals("lifetime", field(() -> base().redirectUrl(REDIRECT).secrets(SECRET).build()));
        }

        @Test
        void refusesAnIdleTimeOf0() {
            assertEquals("lifetime.idle", field(() -> web().lifetime(0, 5).build()));
        }
    }

    @ParameterizedTest
    @ValueSource(strings = {"ZITADEL_ISSUER", "ZITADEL_REDIRECT_URL", "ZITADEL_SECRET", "ZITADEL_SESSION_IDLE",
            "ZITADEL_SESSION_MAX"})
    void namesTheMissingVariable(String name) {
        var env = full();
        env.remove(name);
        assertEquals(name, field(() -> ZitadelAuthConfig.fromEnv(env)));
    }

    @Nested
    class HostedSettingsFromEnv {
        @Test
        void readsTheThreeVariables() {
            var config = ZitadelAuthConfig.fromEnv(hostedEnv());
            assertTrue(config.hosted());
            assertEquals(ISSUER, config.issuer().value());
            assertEquals("abc", config.projectId().value());
            assertEquals("s", config.projectSecret().reveal());
        }

        @Test
        void namesTheMissingVariable() {
            for (var name : List.of("ZITADEL_URL", "ZITADEL_PROJECT_SECRET")) {
                var env = hostedEnv();
                env.remove(name);
                assertEquals(name, field(() -> ZitadelAuthConfig.fromEnv(env)));
            }
        }
    }

    @Test
    void staysInTheOIDCModeWithAProjectID() {
        var env = full();
        env.put("ZITADEL_PROJECT_ID", "abc");
        var config = ZitadelAuthConfig.fromEnv(env);
        assertFalse(config.hosted());
        assertEquals(ISSUER, config.issuer().value());
        assertEquals("app", config.clientId().value());
    }

    @Nested
    class HostedDefaults {
        @Test
        void fillsTheLoginPageAndTheTimeLimit() {
            var config = ZitadelAuthConfig.fromEnv(hostedEnv());
            assertEquals("/login", config.loginPath());
            assertEquals(java.time.Duration.ofSeconds(5), config.proxyTimeout());
            assertFalse(config.trustForwardedHeaders());
        }

        @Test
        void refusesAWrongField() {
            var hosted = ZitadelAuthConfig.builder().issuer(ISSUER).projectId("abc");
            assertEquals("projectSecret", field(hosted::build));
            assertEquals("proxyTimeout", field(() -> hosted.projectSecret("s")
                    .proxyTimeout(java.time.Duration.ofSeconds(-1)).build()));
            assertThrows(ZitadelAuthException.class, () -> new ZitadelSignInOptions(null, "other", null).check());
        }

        @Test
        void needsNoWebSecretWithARedirectAddress() {
            var config = ZitadelAuthConfig.builder().issuer(ISSUER).projectId("abc").projectSecret("s")
                    .redirectUrl("https://app.example/auth/callback").build();
            assertTrue(config.hosted());
        }
    }

    @Nested
    class LoginPathVectors {
        @Test
        void accepts() {
            for (var one : Json.list(Json.parse(LOGIN_PATHS_VALID))) {
                String path = (String) one;
                assertEquals(path, base().loginPath(path).build().loginPath());
            }
        }

        @Test
        void refuses() {
            for (var one : Json.list(Json.parse(LOGIN_PATHS_INVALID))) {
                String path = (String) one;
                assertFalse(ZitadelAuthConfig.localPath(path), path);
                if (!path.isEmpty()) {
                    assertEquals("loginPath", field(() -> base().loginPath(path).build()), path);
                }
            }
        }
    }

    @Nested
    class SignInOptionVectors {
        @Test
        void accepts() {
            for (var one : Json.list(Json.parse(SIGN_IN_OPTIONS_VALID))) {
                Map<String, Object> c = Json.map(one);
                assertDoesNotThrow(signIn(c)::check, c.toString());
            }
        }

        @Test
        void refuses() {
            for (var one : Json.list(Json.parse(SIGN_IN_OPTIONS_INVALID))) {
                Map<String, Object> c = Json.map(one);
                assertThrows(ZitadelAuthException.class, signIn(c)::check, c.toString());
            }
        }
    }
}
