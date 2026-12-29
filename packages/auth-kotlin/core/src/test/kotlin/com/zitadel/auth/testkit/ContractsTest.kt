package com.zitadel.auth.testkit

import com.zitadel.auth.auth.ZitadelAuth
import com.zitadel.auth.auth.ZitadelAuthOptions
import com.zitadel.auth.authorize.ZitadelAssurance
import com.zitadel.auth.authorize.ZitadelAssuranceStep
import com.zitadel.auth.authorize.ZitadelIssuerStep
import com.zitadel.auth.authorize.ZitadelPkceStep
import com.zitadel.auth.authorize.ZitadelResourceStep
import com.zitadel.auth.authorize.ZitadelStateStep
import com.zitadel.auth.client.ZitadelMemoryTokenStore
import com.zitadel.auth.config.ZitadelAuthConfig
import com.zitadel.auth.config.ZitadelLifetime
import com.zitadel.auth.credential.ZitadelAccessToken
import com.zitadel.auth.credential.ZitadelPublicCredential
import com.zitadel.auth.credential.ZitadelRefreshToken
import com.zitadel.auth.credential.ZitadelSealer
import com.zitadel.auth.credential.ZitadelSecret
import com.zitadel.auth.credential.ZitadelSecretCredential
import com.zitadel.auth.dialect.ZitadelExpectation
import com.zitadel.auth.dialect.ZitadelV4Dialect
import com.zitadel.auth.dialect.ZitadelV5Dialect
import com.zitadel.auth.grant.ZitadelAssertionGrant
import com.zitadel.auth.grant.ZitadelCodeGrant
import com.zitadel.auth.grant.ZitadelRefreshGrant
import com.zitadel.auth.grant.ZitadelServiceGrant
import com.zitadel.auth.guard.ZitadelGuard
import com.zitadel.auth.guard.ZitadelProceed
import com.zitadel.auth.identifier.ZitadelAudience
import com.zitadel.auth.identifier.ZitadelClientId
import com.zitadel.auth.identifier.ZitadelResourceUrl
import com.zitadel.auth.identifier.ZitadelRole
import com.zitadel.auth.jose.Jwe
import com.zitadel.auth.jose.TestKeys
import com.zitadel.auth.jose.ZitadelClaims
import com.zitadel.auth.jose.ZitadelPemDecrypter
import com.zitadel.auth.jose.ZitadelPemSigner
import com.zitadel.auth.permission.ZitadelQuestion
import com.zitadel.auth.permission.ZitadelRoleDecider
import com.zitadel.auth.port.ZitadelClock
import com.zitadel.auth.port.ZitadelHttpRequest
import com.zitadel.auth.port.ZitadelMemoryCache
import com.zitadel.auth.port.ZitadelMemoryLocker
import com.zitadel.auth.port.ZitadelRandom
import com.zitadel.auth.proof.ZitadelHttpSignatureChecker
import com.zitadel.auth.proof.ZitadelHttpSignatureSender
import com.zitadel.auth.session.ZitadelCookieSession
import com.zitadel.auth.session.ZitadelMemoryStore
import com.zitadel.auth.session.ZitadelStoredSession
import kotlin.test.Test
import kotlin.test.assertFailsWith

class ContractsTest {
    companion object {
        private val CLOCK = ZitadelFixedClock(1_800_000_000L)
        private val ISSUER = ZitadelFakeIssuer("https://issuer.example.com", CLOCK)
        private val AUTH =
            ZitadelAuth(config(), ZitadelAuthOptions.builder().http(ISSUER).clock(CLOCK).build())
        private val SECRET = ZitadelSecret.of("s".repeat(32))
        private val SIGNER: ZitadelPemSigner = TestKeys.signer()

        private fun config(): ZitadelAuthConfig =
            ZitadelAuthConfig.builder()
                .issuer("https://issuer.example.com")
                .clientId("app")
                .redirectUrl("https://app.example.com/auth/callback")
                .secrets(ZitadelFakeUser.TEST_SECRET)
                .lifetime(3600, 86_400)
                .build()
    }

    @Test
    fun applicationContracts() {
        val user = ZitadelExpectation(AUTH.config().issuer, listOf(ZitadelAudience.of("app")), null)
        ZitadelTokenSourceContract.verify(AUTH.tokens().service())
        ZitadelLoginHookContract.verify(
            { session -> session },
            ZitadelFakeUser.session(CLOCK).build(),
        )
        val logout =
            ZitadelAuth(
                config(),
                ZitadelAuthOptions.builder()
                    .http(ISSUER)
                    .sessionSource(
                        ZitadelStoredSession(
                            ZitadelMemoryStore(),
                            ZitadelSealer(listOf(SECRET)),
                            ZitadelLifetime(3600, 86_400),
                            CLOCK,
                            true,
                        ),
                    )
                    .build(),
            )
        ZitadelLogoutReceiverContract.verify(logout.logout().backChannel())
        ZitadelTokenVerifierContract.verify(
            AUTH.tokenVerifier(),
            ZitadelAccessToken.of(ISSUER.sign(mapOf("aud" to "app"))),
            user,
        )
        ZitadelGuardContract.verify(AUTH.guards().login())
        ZitadelDialectContract.verify(ZitadelV4Dialect())
        ZitadelDialectContract.verify(ZitadelV5Dialect())
    }

    @Test
    fun credentialAndGrantContracts() {
        val client = ZitadelClientId.of("c")
        ZitadelCredentialContract.verify(ZitadelPublicCredential(client))
        ZitadelCredentialContract.verify(ZitadelSecretCredential(client, SECRET))
        ZitadelGrantContract.verify(ZitadelServiceGrant())
        ZitadelGrantContract.verify(
            ZitadelCodeGrant("c", "v", "https://app.example.com/cb", emptyList()),
        )
        ZitadelGrantContract.verify(ZitadelRefreshGrant(ZitadelRefreshToken.of("r")))
        ZitadelGrantContract.verify(
            ZitadelAssertionGrant(SIGNER, "u", "https://id.example.com", emptyList(), CLOCK),
        )
    }

    @Test
    fun deciderContract() {
        val principal = AUTH.dialect().principal(ZitadelClaims(mapOf("sub" to "a")))
        val question = ZitadelQuestion(principal, ZitadelRole.of("r"), null, null)
        ZitadelDeciderContract.verify(ZitadelRoleDecider(), listOf(question))
    }

    @Test
    fun keyContracts() {
        val rsa = TestKeys.rsa(2048)
        val token =
            Jwe.of(
                    "RSA-OAEP-256",
                    "A256GCM",
                    rsa.public,
                    "{\"alg\":\"RSA-OAEP-256\",\"enc\":\"A256GCM\"}",
                )
                .seal()
        ZitadelSignerContract.verify(SIGNER)
        ZitadelDecrypterContract.verify(ZitadelPemDecrypter(TestKeys.pem(rsa)), token, "hello")
    }

    @Test
    fun portContracts() {
        ZitadelCacheContract.verify(ZitadelMemoryCache())
        ZitadelLockerContract.verify(ZitadelMemoryLocker())
        ZitadelClockContract.verify(ZitadelClock.SYSTEM)
        assertFailsWith<AssertionError> {
            ZitadelGuardContract.verify(ZitadelGuard { _, _ -> ZitadelProceed.anonymous() })
        }
    }

    @Test
    fun proofAndStepContracts() {
        val sender = ZitadelHttpSignatureSender(SIGNER)
        val request = ZitadelHttpRequest.of("POST", "https://api.example.com/").withBody("{}")
        ZitadelProofSenderContract.verify(sender)
        ZitadelProofCheckerContract.verify(
            ZitadelHttpSignatureChecker(listOf(SIGNER.publicKey)),
            ZitadelClaims(emptyMap()),
        ) {
            sender.prove(request, null, null)
        }
        ZitadelAuthorizeStepContract.verify(ZitadelStateStep(ZitadelRandom.secure()))
        ZitadelAuthorizeStepContract.verify(ZitadelPkceStep(ZitadelRandom.secure()))
        ZitadelAuthorizeStepContract.verify(ZitadelIssuerStep())
        ZitadelAuthorizeStepContract.verify(
            ZitadelResourceStep(listOf(ZitadelResourceUrl.of("https://api.example.com"))),
        )
        ZitadelAuthorizeStepContract.verify(
            ZitadelAssuranceStep(ZitadelAssurance(false, null, null), listOf("mfa")),
        )
    }

    @Test
    fun sessionContracts() {
        ZitadelUserSessionSourceContract.verify(
            ZitadelCookieSession(
                ZitadelSealer(listOf(SECRET)),
                ZitadelLifetime(3600, 86_400),
                CLOCK,
                true,
            ),
        )
        ZitadelUserSessionStoreContract.verify(ZitadelMemoryStore())
        ZitadelSessionIndexContract.verify(ZitadelMemoryStore())
        ZitadelTokenStoreContract.verify(ZitadelMemoryTokenStore())
    }
}
