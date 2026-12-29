package com.zitadel.auth.authorize

import com.zitadel.auth.failure.ZitadelAuthException
import com.zitadel.auth.failure.ZitadelErrorCode
import com.zitadel.auth.identifier.ZitadelResourceUrl
import com.zitadel.auth.internal.Bytes
import com.zitadel.auth.internal.Json
import com.zitadel.auth.internal.Params
import com.zitadel.auth.port.ZitadelRandom
import java.time.Instant
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertFalse
import kotlin.test.assertNotEquals
import kotlin.test.assertNotNull
import kotlin.test.assertTrue

private const val PKCE_CASES =
    "[{\"verifier\":\"dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk\",\"challenge\":\"E9Melhoa2OwvFrEMTJguC" +
        "HaoeK1t8URWbuGJSstw-cM\"},{\"verifier\":\"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa\",\"challenge" +
        "\":\"ZtNPunH49FD35FWYhT5Tv8I7vRKQJ8uxMaL0_9eHjNA\"},{\"verifier\":\"0123456789-._~ABCDEFGHIJKLMNOPQR" +
        "STUVWXYZabcdefgh\",\"challenge\":\"i_caBufRJjOkDKFmp-Kjis2bTbI-Qv4ZqkKLiIwoPp8\"}]"

private val REQUEST = ZitadelAuthorizeRequest(Params(), null, null, null)

private fun answer(
    state: String?,
    required: Boolean,
    vararg pairs: String,
): ZitadelAuthorizeAnswer {
    val params = Params()
    for (i in pairs.indices step 2) {
        params.set(pairs[i], pairs[i + 1])
    }
    return ZitadelAuthorizeAnswer(params, state, null, null, "i", required)
}

private fun code(block: () -> Unit): ZitadelErrorCode =
    assertFailsWith<ZitadelAuthException>(block = block).code()

class AuthorizeTest {
    @Test
    fun pKCECases() {
        for (one in Json.list(Json.parse(PKCE_CASES))) {
            val c = Json.map(one)
            assertEquals(c["challenge"], Bytes.sha256Url(checkNotNull(Json.text(c["verifier"]))))
        }
    }

    @Test
    fun pKCEVectorOfRFC7636() {
        assertEquals(
            "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM",
            Bytes.sha256Url("dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"),
        )
    }

    @Test
    fun stateStep() {
        val step = ZitadelStateStep(ZitadelRandom.secure())
        val request = step.prepare(REQUEST)
        val state = checkNotNull(request.state)
        val nonce = checkNotNull(request.nonce)
        assertNotNull(state)
        assertNotEquals(state, nonce)
        step.accept(answer(state, false, "state", state))
        for (other in listOf("other", "")) {
            assertEquals(
                ZitadelErrorCode.CALLBACK_INVALID,
                code { step.accept(answer(state, false, "state", other)) },
            )
        }
        assertFailsWith<RuntimeException> {
            ZitadelStateStep(ZitadelRandom { throw IllegalStateException("no random") })
                .prepare(REQUEST)
        }
    }

    @Test
    fun pKCEStep() {
        val step = ZitadelPkceStep(ZitadelRandom.secure())
        val request = step.prepare(REQUEST)
        assertEquals(
            Bytes.sha256Url(checkNotNull(request.verifier)),
            request.params.get("code_challenge"),
        )
        assertEquals("S256", request.params.get("code_challenge_method"))
        assertEquals(ZitadelErrorCode.CALLBACK_INVALID, code { step.accept(answer(null, false)) })
    }

    @Test
    fun issuerStep() {
        val step = ZitadelIssuerStep()
        step.accept(answer(null, true, "iss", "i"))
        step.accept(answer(null, false))
        assertEquals(ZitadelErrorCode.ISSUER_MISMATCH, code { step.accept(answer(null, true)) })
        assertEquals(
            ZitadelErrorCode.ISSUER_MISMATCH,
            code { step.accept(answer(null, false, "iss", "j")) },
        )
    }

    @Test
    fun resourceAndAssuranceSteps() {
        val resources =
            ZitadelResourceStep(
                    listOf(ZitadelResourceUrl.of("https://a"), ZitadelResourceUrl.of("https://b")),
                )
                .prepare(REQUEST)
        assertEquals(2, resources.params.all("resource").size)
        val assured =
            ZitadelAssuranceStep(ZitadelAssurance(true, 3600L, null), listOf("mfa"))
                .prepare(REQUEST)
        assertEquals("3600", assured.params.get("max_age"))
        assertEquals("mfa", assured.params.get("acr_values"))
    }

    @Test
    fun assuranceMet() {
        val now = Instant.ofEpochSecond(10_000)
        val assurance = ZitadelAssurance(true, 60L, null)
        val mfa = listOf("mfa")
        assertTrue(assurance.met("mfa", null, now, now, 0, mfa))
        assertTrue(assurance.met(null, mfa, now, now, 0, mfa))
        assertFalse(assurance.met("pwd", null, now, now, 0, mfa))
        assertFalse(assurance.met("mfa", null, now.minusSeconds(3600), now, 0, mfa))
        assertFalse(assurance.met("mfa", null, null, now, 0, mfa))
        assertFalse(ZitadelAssurance(false, null, listOf("x")).met("y", null, now, now, 0, mfa))
    }

    @Test
    fun assuranceHasOneJSONForm() {
        val json = Json.write(ZitadelAssurance(true, 300L, listOf("a")).toWire())
        assertEquals("{\"mfa\":true,\"maxAgeSeconds\":300,\"acrValues\":[\"a\"]}", json)
        assertEquals(
            300L,
            checkNotNull(ZitadelAssurance.fromWire(Json.`object`(json))).maxAgeSeconds,
        )
    }
}
