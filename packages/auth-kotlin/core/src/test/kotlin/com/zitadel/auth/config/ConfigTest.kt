package com.zitadel.auth.config

import com.zitadel.auth.failure.ZitadelAuthException
import java.time.Duration
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertFalse
import kotlin.test.assertNull
import kotlin.test.assertTrue

class ConfigTest {
    private fun signIn(
        accountName: String?,
        flowPurpose: String?,
        teamId: String?,
    ): ZitadelSignInOptions = ZitadelSignInOptions(accountName, flowPurpose, teamId)

    private fun full(): MutableMap<String, String> =
        mutableMapOf(
            "ZITADEL_ISSUER" to "https://id.example.com",
            "ZITADEL_CLIENT_ID" to "app",
            "ZITADEL_REDIRECT_URL" to "https://app.example.com/auth/callback",
            "ZITADEL_SECRET" to "a".repeat(32) + "," + "b".repeat(32),
            "ZITADEL_SESSION_IDLE" to "60",
            "ZITADEL_SESSION_MAX" to "120",
        )

    private fun hostedEnv(): MutableMap<String, String> =
        mutableMapOf(
            "ZITADEL_URL" to "https://id.example.com",
            "ZITADEL_PROJECT_ID" to "abc",
            "ZITADEL_PROJECT_SECRET" to "s",
        )

    private fun field(action: () -> Any?): String? =
        assertFailsWith<ZitadelAuthException> { action() }.field()

    private fun base(): ZitadelAuthConfig.Builder =
        ZitadelAuthConfig.builder().issuer("https://id.example.com").clientId("app")

    @Test
    fun loginPathCases() {
        val valid = listOf("/login", "/auth/sign-in", "/login/", "/login?lang=de", "/a.b/login")
        val invalid =
            listOf(
                "",
                "login",
                "//evil.example",
                "https://evil.example/login",
                "/\\evil.example",
                "/a//b",
                "/../admin",
                "/a/%2e%2e/b",
                "/./login",
                "/\tlogin",
                "/log\nin",
            )
        for (path in valid) {
            assertTrue(ZitadelAuthConfig.localPath(path), path)
        }
        for (path in invalid) {
            assertFalse(ZitadelAuthConfig.localPath(path), path)
        }
    }

    @Test
    fun signInOptionCases() {
        val valid =
            listOf(
                signIn(null, null, null),
                signIn("ada@example.com", "reauth", "acme"),
                signIn(null, "link_account", null),
            )
        val invalid =
            listOf(
                signIn(null, "other", null),
                signIn("a".repeat(255), null, null),
                signIn("a\u0000b", null, null),
                signIn("a\u202eb", null, null),
                signIn(null, null, "a".repeat(129)),
                signIn(null, null, "a\nb"),
            )
        for (options in valid) {
            options.check()
        }
        for (options in invalid) {
            assertFailsWith<ZitadelAuthException> { options.check() }
        }
    }

    @Test
    fun fromEnv() {
        val config = ZitadelAuthConfig.fromEnv(full())
        assertEquals(2, config.secrets?.size)
        assertEquals(120L, config.lifetime?.maxSeconds)
        assertNull(config.clientSecret)
    }

    @Test
    fun fromEnvNamesTheVariable() {
        val broken =
            mapOf(
                "ZITADEL_ISSUER" to "",
                "ZITADEL_CLIENT_ID" to "",
                "ZITADEL_CLIENT_SECRET" to "",
                "ZITADEL_SESSION_IDLE" to "x",
                "ZITADEL_SESSION_MAX" to "0",
                "ZITADEL_SECRET" to "a,,b",
            )
        for ((name, value) in broken) {
            val env = full()
            env[name] = value
            assertEquals(name, field { ZitadelAuthConfig.fromEnv(env) }, name)
        }
    }

    @Test
    fun withDefaults() {
        val config = base().build()
        assertEquals(60L, config.leeway())
        assertEquals("/", config.defaultReturnTo)
        assertNull(config.redirectUrl)
        assertEquals(0L, base().leewaySeconds(0).build().leeway())
        assertEquals("issuer", field { base().issuer("http://id.example.com").build() })
        assertNull(ZitadelAuthConfig.builder().issuer("https://id.example.com").build().clientId)
        assertEquals(
            "clientId",
            field {
                ZitadelAuthConfig.builder()
                    .issuer("https://id.example.com")
                    .clientSecret("s")
                    .build()
            },
        )
        assertEquals(
            "clientId",
            field {
                ZitadelAuthConfig.builder()
                    .issuer("https://id.example.com")
                    .build()
                    .requireClientId()
            },
        )
        assertEquals("leewaySeconds", field { base().leewaySeconds(-1).build() })
        assertEquals("leewaySeconds", field { base().leewaySeconds(301).build() })
        assertEquals(300L, base().leewaySeconds(300).build().leeway())
        assertEquals("defaultReturnTo", field { base().defaultReturnTo("//evil.example").build() })
    }

    @Test
    fun validateWebLogin() {
        val url = "https://app.example.com/auth/callback"
        val secret = "a".repeat(32)
        assertEquals("redirectUrl", field { base().secrets(secret).lifetime(60, 120).build() })
        assertEquals("secrets", field { base().redirectUrl(url).lifetime(60, 120).build() })
        assertEquals("lifetime", field { base().redirectUrl(url).secrets(secret).build() })
        assertEquals(
            "lifetime.idle",
            field { base().redirectUrl(url).secrets(secret).lifetime(0, 120).build() },
        )
        assertEquals(
            "lifetime.max",
            field { base().redirectUrl(url).secrets(secret).lifetime(60, 0).build() },
        )
    }

    @Test
    fun hostedSettingsFromEnv() {
        val config = ZitadelAuthConfig.fromEnv(hostedEnv())
        assertTrue(config.hosted())
        assertEquals("https://id.example.com", config.issuer.value)
        assertEquals("abc", config.projectId?.value)
        assertEquals("s", config.projectSecret?.reveal())
        for (name in listOf("ZITADEL_URL", "ZITADEL_PROJECT_SECRET")) {
            val env = hostedEnv()
            env.remove(name)
            assertEquals(name, field { ZitadelAuthConfig.fromEnv(env) })
        }
    }

    @Test
    fun aClientIDKeepsTheOIDCSettings() {
        val env = full()
        env["ZITADEL_PROJECT_ID"] = "abc"
        val config = ZitadelAuthConfig.fromEnv(env)
        assertFalse(config.hosted())
        assertEquals("app", config.clientId?.value)
    }

    @Test
    fun hostedDefaults() {
        val config = ZitadelAuthConfig.fromEnv(hostedEnv())
        assertEquals("/login", config.loginPath)
        assertEquals(Duration.ofSeconds(5), config.proxyTimeout)
        assertFalse(config.trustForwardedHeaders)
        val hosted = ZitadelAuthConfig.builder().issuer("https://id.example.com").projectId("abc")
        assertEquals("projectSecret", field { hosted.build() })
        assertEquals(
            "proxyTimeout",
            field { hosted.projectSecret("s").proxyTimeout(Duration.ofSeconds(-1)).build() },
        )
        assertFailsWith<ZitadelAuthException> { ZitadelSignInOptions(null, "other", null).check() }
    }
}
