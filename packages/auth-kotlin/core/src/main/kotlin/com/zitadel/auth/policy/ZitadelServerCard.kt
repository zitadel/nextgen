package com.zitadel.auth.policy

import com.zitadel.auth.failure.ZitadelAuthException
import com.zitadel.auth.internal.Json
import com.zitadel.auth.port.ZitadelHttpRequest
import com.zitadel.auth.port.ZitadelHttpResponse
import java.net.URI

/**
 * The server card of an MCP server, served as the document that clients read to learn about it. The
 * [name], [version] and [description] must be non-empty, or the card is a configuration error. The
 * [title], [websiteUrl], [repository] and [icons] may be null, and the card leaves them out.
 */
data class ZitadelServerCard(
    val name: String?,
    val version: String?,
    val description: String?,
    val title: String? = null,
    val websiteUrl: URI? = null,
    val repository: Map<String, String>? = null,
    val icons: List<Map<String, String>>? = null,
) {
    /**
     * Serves the card with the streamable HTTP remote at [url], and refuses any method but GET and
     * HEAD.
     */
    internal fun serve(url: String): (ZitadelHttpRequest) -> ZitadelHttpResponse {
        val cardName = name
        val cardVersion = version
        val cardDescription = description
        if (
            cardName.isNullOrEmpty() ||
                cardVersion.isNullOrEmpty() ||
                cardDescription.isNullOrEmpty()
        ) {
            throw ZitadelAuthException.config("serverCard")
        }
        return document(
            Json.of(
                "name",
                cardName,
                "version",
                cardVersion,
                "description",
                cardDescription,
                "title",
                title,
                "websiteUrl",
                websiteUrl?.toString(),
                "repository",
                repository,
                "icons",
                icons,
                "remotes",
                listOf(
                    Json.of(
                        "type",
                        "streamable-http",
                        "url",
                        url,
                        "supportedProtocolVersions",
                        PROTOCOL_VERSIONS,
                    ),
                ),
            ),
            "application/json",
        )
    }

    /** The companion of the server cards. */
    companion object {
        /** The MCP protocol versions that the remote of a card supports. */
        val PROTOCOL_VERSIONS: List<String> = listOf("2026-07-28", "2025-11-25", "2025-06-18")

        private fun document(
            value: Any?,
            type: String,
        ): (ZitadelHttpRequest) -> ZitadelHttpResponse {
            val body = Json.write(value)
            return { request ->
                if (request.method != "GET" && request.method != "HEAD") {
                    ZitadelHttpResponse.of(405).withHeader("allow", "GET, HEAD")
                } else {
                    val response =
                        if (request.method == "HEAD") ZitadelHttpResponse.of(200)
                        else ZitadelHttpResponse.of(200, body)
                    response
                        .withHeader("content-type", type)
                        .withHeader("access-control-allow-origin", "*")
                        .withHeader("cache-control", "public, max-age=3600")
                }
            }
        }

        /** The AI catalog that lists the server cards at [cards]. */
        internal fun catalog(cards: List<URI>): (ZitadelHttpRequest) -> ZitadelHttpResponse =
            document(
                Json.of(
                    "specVersion",
                    "1.0",
                    "entries",
                    cards.map { c ->
                        Json.of(
                            "identifier",
                            c.toString(),
                            "mediaType",
                            "application/mcp-server-card+json",
                            "url",
                            c.toString(),
                        )
                    },
                ),
                "application/ai-catalog+json",
            )
    }
}
