package com.zitadel.auth.credential

import com.zitadel.auth.failure.ZitadelAuthException
import com.zitadel.auth.identifier.ZitadelClientId
import com.zitadel.auth.internal.Params
import com.zitadel.auth.jose.TestKeys
import com.zitadel.auth.jose.ZitadelJwt
import com.zitadel.auth.jose.ZitadelJwtExpectation
import java.util.Base64
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertNotNull
import kotlin.test.assertNull

class CredentialTest {
    private fun request(): ZitadelTokenRequest =
        ZitadelTokenRequest(
            "https://id.example.com/token",
            emptyMap(),
            Params(),
            "https://id.example.com",
            ZitadelClientId.of("app"),
        )

    @Test
    fun publicCredential() {
        val input = request()
        val result = ZitadelPublicCredential(ZitadelClientId.of("app")).authenticate(input)
        assertEquals("app", result.body.get("client_id"))
        assertNull(result.headers["authorization"])
        assertNull(input.body.get("client_id"))
    }

    @Test
    fun secretCredential() {
        val secret = ZitadelSecret.of("p w:d")
        val header =
            ZitadelSecretCredential(ZitadelClientId.of("app"), secret).authenticate(request())
        assertEquals(
            "Basic " +
                Base64.getEncoder().encodeToString("app:p+w%3Ad".toByteArray(Charsets.UTF_8)),
            header.headers["authorization"],
        )
        assertNull(header.body.get("client_secret"))
        val body =
            ZitadelSecretCredential(
                    ZitadelClientId.of("job"),
                    secret,
                    ZitadelSecretCredential.Placement.BODY,
                )
                .authenticate(request())
        assertEquals("p w:d", body.body.get("client_secret"))
        assertEquals("job", body.body.get("client_id"))
        assertFailsWith<ZitadelAuthException> { ZitadelSecret.of("") }
    }

    @Test
    fun signedCredential() {
        val signer = TestKeys.signer()
        val result = ZitadelSignedCredential(signer).authenticate(request())
        val claims =
            ZitadelJwt()
                .verify(
                    requireNotNull(result.body.get("client_assertion")),
                    { listOf(signer.publicKey) },
                    ZitadelJwtExpectation.of("app", "https://id.example.com")
                        .withTypes("client-authentication+jwt"),
                )
        assertEquals("app", claims.text("sub"))
        assertNotNull(claims.text("jti"))
    }
}
