package com.zitadel.auth.metadata

import com.zitadel.auth.failure.ZitadelAuthException
import com.zitadel.auth.failure.ZitadelErrorCode
import com.zitadel.auth.internal.Json
import com.zitadel.auth.internal.Urls
import com.zitadel.auth.port.ZitadelHttpRequest
import com.zitadel.auth.port.ZitadelHttpResponse
import com.zitadel.auth.port.ZitadelServices
import com.zitadel.auth.telemetry.ZitadelAttributes
import java.io.IOException
import java.net.URI

private const val FRESH_SECONDS = 3600L
private const val RETRY_SECONDS = 30L
private const val KEPT_SECONDS = 86_400L

private class Kept(val metadata: ZitadelServerMetadata, val until: Long)

private class Outcome {
    var temporary = false
    var invalid = false
}

/**
 * Reads and caches the server metadata of an issuer, so that a login does not ask the server on
 * every call. The copy is fresh for an hour. While the server fails for a short time, the old copy
 * is used for 24 hours at most, and the server is asked again after 30 seconds. An invalid answer
 * is an error, and it drops the old copy. A cache that fails holds nothing and takes nothing, so a
 * cache outage only costs a call to the server. Building it makes no call.
 */
class ZitadelDiscovery(private val services: ZitadelServices) {

    /**
     * The metadata of the issuer, from the cache when it is fresh, else from the discovery document
     * of the server. The first address is the OpenID Connect discovery document, and the second is
     * the RFC 8414 document of the origin. The answer is read with the configured timeout and the
     * response size limit, and a redirect is refused.
     *
     * @throws ZitadelAuthException `server_unavailable` when the server fails and no old copy can
     *   be used, and `server_refused` or `issuer_mismatch` when the server answers with a document
     *   that the library refuses
     */
    fun discover(issuer: String): ZitadelServerMetadata {
        val key = "zitadel:metadata:$issuer"
        val entry = kept(tolerate({ services.cache.get(key) }, null), issuer)
        val old = entry?.metadata
        if (entry != null && entry.until > now()) {
            return entry.metadata
        }
        val retry = "zitadel:metadata-retry:$issuer"
        if (old != null && !tolerate({ services.cache.addIfAbsent(retry, RETRY_SECONDS) }, true)) {
            return old
        }
        val outcome = Outcome()
        try {
            val attributes = LinkedHashMap<String, Any>()
            return services.telemetry.observe(ZitadelAttributes.SPAN_METADATA_FETCH, attributes) {
                span ->
                fetch(issuer, key, span, outcome)
            }
        } catch (e: ZitadelAuthException) {
            if (old != null && outcome.temporary) {
                return old
            }
            if (old != null && outcome.invalid) {
                put(key, "{}", 1L)
            }
            throw e
        }
    }

    private fun <T> tolerate(work: () -> T, otherwise: T): T =
        try {
            work()
        } catch (e: RuntimeException) {
            otherwise
        }

    private fun put(key: String, value: String, lifeSeconds: Long) {
        tolerate({ services.cache.put(key, value, lifeSeconds) }, Unit)
    }

    private fun now(): Long = services.clock.now().epochSecond

    private fun kept(text: String?, issuer: String): Kept? {
        if (text == null) {
            return null
        }
        return try {
            val entry = Json.map(Json.parse(text))
            val until = entry["until"] as? Number ?: return null
            Kept(ZitadelServerMetadata.parse(entry["document"], issuer), until.toLong())
        } catch (e: IllegalArgumentException) {
            null
        } catch (e: ZitadelAuthException) {
            null
        }
    }

    private fun fetch(
        issuer: String,
        key: String,
        attributes: MutableMap<String, Any>,
        outcome: Outcome,
    ): ZitadelServerMetadata {
        val url = URI.create(issuer)
        val path = Urls.path(url).removeSuffix("/")
        val addresses =
            listOf(
                issuer.removeSuffix("/") + "/.well-known/openid-configuration",
                Urls.origin(url) + "/.well-known/oauth-authorization-server" + path,
            )
        var down = false
        for (address in addresses) {
            val response = exchange(address, attributes, outcome)
            if (response.ok()) {
                return metadataOf(response, issuer, key, outcome)
            }
            down = down || response.status >= 500 || response.status == 429
        }
        outcome.temporary = down
        outcome.invalid = !down
        throw ZitadelAuthException(
            if (down) ZitadelErrorCode.SERVER_UNAVAILABLE else ZitadelErrorCode.SERVER_REFUSED,
        )
    }

    private fun exchange(
        address: String,
        attributes: MutableMap<String, Any>,
        outcome: Outcome,
    ): ZitadelHttpResponse =
        try {
            val response =
                services.http.send(
                    ZitadelHttpRequest(
                        "GET",
                        URI.create(address),
                        mapOf("accept" to listOf("application/json")),
                        null,
                    ),
                    services.timeout,
                )
            attributes[ZitadelAttributes.STATUS_CODE] = response.status
            response
        } catch (e: IOException) {
            throw unavailable(outcome, e)
        } catch (e: IllegalArgumentException) {
            throw unavailable(outcome, e)
        }

    private fun unavailable(outcome: Outcome, cause: Throwable): ZitadelAuthException {
        outcome.temporary = true
        return ZitadelAuthException(ZitadelErrorCode.SERVER_UNAVAILABLE, cause)
    }

    private fun metadataOf(
        response: ZitadelHttpResponse,
        issuer: String,
        key: String,
        outcome: Outcome,
    ): ZitadelServerMetadata =
        try {
            val document = Json.parse(response.text())
            val metadata = ZitadelServerMetadata.parse(document, issuer)
            put(
                key,
                Json.write(mapOf("until" to now() + FRESH_SECONDS, "document" to document)),
                KEPT_SECONDS,
            )
            metadata
        } catch (e: IllegalArgumentException) {
            outcome.invalid = true
            throw ZitadelAuthException(ZitadelErrorCode.SERVER_UNAVAILABLE, e)
        } catch (e: ZitadelAuthException) {
            outcome.invalid = true
            throw e
        }
}
