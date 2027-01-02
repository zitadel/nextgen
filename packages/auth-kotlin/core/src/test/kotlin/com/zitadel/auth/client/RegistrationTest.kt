package com.zitadel.auth.client

import com.zitadel.auth.failure.ZitadelAuthException
import com.zitadel.auth.jose.ZitadelPemSigner
import com.zitadel.auth.metadata.ZitadelServerMetadata
import com.zitadel.auth.port.ZitadelHttpRequest
import java.net.URI
import java.security.KeyPairGenerator
import java.security.spec.ECGenParameterSpec
import java.util.Base64
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertNull
import org.junit.jupiter.api.Nested

private fun signer(): ZitadelPemSigner {
    val generator = KeyPairGenerator.getInstance("EC")
    generator.initialize(ECGenParameterSpec("secp256r1"))
    val encoded = generator.generateKeyPair().private.encoded
    val pem =
        "-----BEGIN PRIVATE KEY-----\n" +
            Base64.getMimeEncoder().encodeToString(encoded) +
            "\n-----END PRIVATE KEY-----\n"
    return ZitadelPemSigner(pem, "ES256", null)
}

class RegistrationTest {
    private val url = URI.create("https://agent.example.com/client.json")
    private val info = ZitadelClientInfo("a", URI.create("https://a.example/cb"))

    @Nested
    inner class ClientDocument {
        @Test
        fun servesItselfWithALifetime() {
            val handler = ZitadelClientDocument(url, info, null, 600).handler()
            val response = handler.handle(ZitadelHttpRequest.get(url.toString()))
            assertEquals("public, max-age=600", response.header("cache-control"))
            val document = com.zitadel.auth.internal.Json.`object`(response.text())
            assertEquals(url.toString(), document["client_id"])
            assertEquals("web", document["application_type"])
            assertEquals("none", document["token_endpoint_auth_method"])
            assertEquals(405, handler.handle(ZitadelHttpRequest.of("POST", url.toString())).status)
            assertEquals(
                404,
                handler.handle(ZitadelHttpRequest.get(url.resolve("/other").toString())).status,
            )
        }

        @Test
        fun saysNativeForLocalRedirectAddressesOnly() {
            val local = ZitadelClientInfo("a", URI.create("http://127.0.0.1/cb"))
            assertEquals("native", ZitadelClientDocument(url, local).toMap()["application_type"])
        }

        @Test
        fun listsThePublicKeyOfASigner() {
            val key = signer()
            val document = ZitadelClientDocument(url, info, key, 3600).toMap()
            assertEquals("private_key_jwt", document["token_endpoint_auth_method"])
            val keys = ((document["jwks"] as Map<*, *>)["keys"] as List<*>)
            val first = keys[0] as Map<*, *>
            assertEquals("sig", first["use"])
            assertEquals(key.publicKey.algorithm, first["alg"])
        }

        @Test
        fun appliesWhereTheServerReadsDocuments() {
            val document = ZitadelClientDocument(url, info)
            val fields =
                linkedMapOf<String, Any?>(
                    "issuer" to "https://a.example",
                    "authorization_endpoint" to "https://a.example/a",
                    "token_endpoint" to "https://a.example/t",
                )
            assertNull(document.client(ZitadelServerMetadata.parse(fields, "https://a.example")))
            fields["client_id_metadata_document_supported"] = true
            val found = document.client(ZitadelServerMetadata.parse(fields, "https://a.example"))
            assertEquals(url.toString(), found?.clientId?.value)
        }

        @Test
        fun refuses() {
            val rows =
                listOf(
                    "https://agent.example.com",
                    "http://agent.example.com/c.json",
                    "https://u@agent.example.com/c.json",
                    "https://agent.example.com/c.json#x",
                )
            for (address in rows) {
                val error =
                    assertFailsWith<ZitadelAuthException> {
                        ZitadelClientDocument(URI.create(address), info)
                    }
                assertEquals("clientDocument", error.field())
            }
        }
    }
}
