package com.zitadel.auth.port

import java.io.IOException
import java.io.InputStream
import java.time.Duration

/**
 * Sends one request. It must not follow redirects, because a request may carry a token, and it must
 * fail for an answer larger than one megabyte. An answer that is too large or a deadline that
 * passes throws an [IOException].
 */
fun interface ZitadelHttp {
    /**
     * The whole answer to the request, read within [timeout]. A transport that cannot read it
     * throws an [IOException].
     */
    @Throws(IOException::class)
    fun send(request: ZitadelHttpRequest, timeout: Duration): ZitadelHttpResponse

    /**
     * Like [send], but the body of a 200 answer goes to [reader] while the server writes it,
     * without a limit of size or time; [timeout] is the limit until the headers. The call returns
     * when the reader returns. Any other answer is returned in full and the reader is not called. A
     * transport that cannot do this answers 405.
     */
    @Throws(IOException::class)
    fun stream(
        request: ZitadelHttpRequest,
        timeout: Duration,
        reader: (ZitadelHttpResponse, InputStream) -> Unit,
    ): ZitadelHttpResponse = ZitadelHttpResponse.of(405)

    companion object {
        /** The largest answer, in bytes, that [send] reads: one megabyte. */
        const val MAX_ANSWER = 1024 * 1024
    }
}
