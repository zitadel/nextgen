package com.zitadel.auth.credential

import com.zitadel.auth.failure.ZitadelAuthException
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertFalse

class TokenTest {
    @Test
    fun secretsNeverPrint() {
        val token = ZitadelAccessToken.of("topsecret")
        data class Wrapper(val token: ZitadelAccessToken)
        val outs = listOf(token.toString(), Wrapper(token).toString(), "$token ${Wrapper(token)}")
        for (out in outs) {
            assertFalse(out.contains("topsecret"), out)
        }
        assertEquals("topsecret", token.reveal())
    }

    @Test
    fun emptyValuesAreRefused() {
        assertFailsWith<ZitadelAuthException> { ZitadelSecret.of("") }
        assertFailsWith<ZitadelAuthException> { ZitadelRefreshToken.of("") }
        assertFailsWith<ZitadelAuthException> { ZitadelIdToken.of("") }
    }
}
