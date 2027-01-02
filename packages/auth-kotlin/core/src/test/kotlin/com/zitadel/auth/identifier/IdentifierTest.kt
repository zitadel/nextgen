package com.zitadel.auth.identifier

import com.zitadel.auth.failure.ZitadelAuthException
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertFalse

class IdentifierTest {
    @Test
    fun resourceURLAudienceKeepsText() {
        assertEquals(
            "https://api.example.com/",
            ZitadelResourceUrl.of("https://api.example.com/").value,
        )
    }

    @Test
    fun refusesUserInfo() {
        val addresses =
            listOf(
                "https://user:s3cret@a.example",
                "https://user@a.example/x",
                "https://@a.example",
            )
        for (address in addresses) {
            val issuer = assertFailsWith<ZitadelAuthException> { ZitadelIssuer.of(address) }
            val resource = assertFailsWith<ZitadelAuthException> { ZitadelResourceUrl.of(address) }
            assertFalse((issuer.message.orEmpty() + resource.message.orEmpty()).contains("s3cret"))
        }
        assertEquals("https://a.example/@x", ZitadelIssuer.of("https://a.example/@x").value)
        assertEquals("https://a.example/@x", ZitadelResourceUrl.of("https://a.example/@x").value)
    }

    @Test
    fun stringsAndFromRoundTrip() {
        val scopes = listOf("a", "b").map { ZitadelScope.of(it) }
        assertEquals(listOf("a", "b"), scopes.map { it.value })
    }
}
