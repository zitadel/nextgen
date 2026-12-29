package com.zitadel.auth.client

import java.io.ByteArrayInputStream
import java.nio.charset.StandardCharsets
import kotlin.test.Test
import kotlin.test.assertEquals

class CheckedHttpTest {
    @Test
    fun joinsTheChunksOfAStreamedBody() {
        val sent = "4\r\ndata\r\n5\r\n: one\r\n0\r\n\r\n".toByteArray(StandardCharsets.UTF_8)
        val body =
            CheckedHttp.body(
                ByteArrayInputStream(sent),
                mapOf("transfer-encoding" to listOf("chunked")),
            ) {}
        assertEquals("data: one", String(body.readAllBytes(), StandardCharsets.UTF_8))
    }
}
