package com.zitadel.auth.client

import com.zitadel.auth.internal.Urls
import com.zitadel.auth.port.ZitadelHttpRequest
import com.zitadel.auth.port.ZitadelHttpResponse

/**
 * Answers `GET` and `HEAD` at the path of a client document. Any other method gets 405 with the
 * allowed methods, and any other path gets 404. A `HEAD` answer has the headers of a `GET` answer
 * and no body.
 */
class ZitadelClientDocumentHandler
internal constructor(
    private val path: String,
    private val body: String,
    private val cacheForSeconds: Long,
) {
    /**
     * The answer to the request: the document with its cache lifetime, or 404 for another path, or
     * 405 for another method.
     */
    fun handle(request: ZitadelHttpRequest): ZitadelHttpResponse {
        if (Urls.path(request.url) != path) {
            return ZitadelHttpResponse.of(404)
        }
        val head = request.method == "HEAD"
        if (!head && request.method != "GET") {
            return ZitadelHttpResponse.of(405).withHeader("allow", "GET, HEAD")
        }
        return ZitadelHttpResponse.of(200, if (head) "" else body)
            .withHeader("content-type", "application/json")
            .withHeader("cache-control", "public, max-age=$cacheForSeconds")
    }
}
