package com.zitadel.auth.policy

import com.zitadel.auth.failure.ZitadelAuthException
import com.zitadel.auth.internal.Json
import com.zitadel.auth.port.ZitadelHttpRequest
import java.net.URI
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith

internal class CardTest {
    private val card = ZitadelServerCard("com.example/todos", "1", "Todos.")
    private val endpoint = McpFixture().endpoint(McpFixture.Server(), McpFixture.options())

    @Test
    fun describesTheEndpointAndNothingAboutItsTools() {
        val response =
            endpoint.serverCard(card)(ZitadelHttpRequest.get(McpFixture.URL + "/server-card"))
        assertEquals("*", response.header("access-control-allow-origin"))
        val expected =
            mapOf(
                "name" to "com.example/todos",
                "version" to "1",
                "description" to "Todos.",
                "remotes" to
                    listOf(
                        mapOf(
                            "type" to "streamable-http",
                            "url" to McpFixture.URL,
                            "supportedProtocolVersions" to ZitadelServerCard.PROTOCOL_VERSIONS,
                        ),
                    ),
            )
        assertEquals(Json.parse(Json.write(expected)), Json.parse(response.text()))
    }

    @Test
    fun namesVersionsThatTheSdkServes() {
        assertEquals(
            listOf("2026-07-28", "2025-11-25", "2025-06-18"),
            ZitadelServerCard.PROTOCOL_VERSIONS,
        )
    }

    @Test
    fun takesOnlyGetAndHead() {
        val response = endpoint.serverCard(card)(ZitadelHttpRequest.of("POST", McpFixture.URL))
        assertEquals(405, response.status)
    }

    @Test
    fun needsA() {
        for (field in listOf("name", "version", "description")) {
            val broken =
                ZitadelServerCard(
                    if (field == "name") "" else "n",
                    if (field == "version") "" else "1",
                    if (field == "description") "" else "d",
                )
            val error = assertFailsWith<ZitadelAuthException>(field) { endpoint.serverCard(broken) }
            assertEquals("serverCard", error.field())
        }
    }

    @Test
    fun listsTheCards() {
        val response =
            endpoint.aiCatalog(listOf(URI.create(McpFixture.URL + "/server-card")))(
                ZitadelHttpRequest.get(McpFixture.URL),
            )
        val entries = Json.list(Json.`object`(response.text())["entries"])
        assertEquals(McpFixture.URL + "/server-card", Json.map(entries[0])["url"])
    }
}
