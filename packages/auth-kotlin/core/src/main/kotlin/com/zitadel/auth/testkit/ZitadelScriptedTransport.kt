package com.zitadel.auth.testkit

import com.zitadel.auth.port.ZitadelHttp
import com.zitadel.auth.port.ZitadelHttpRequest
import com.zitadel.auth.port.ZitadelHttpResponse
import java.io.IOException
import java.time.Duration
import java.util.ArrayDeque

/**
 * A transport for tests. It answers with the responses that a test queued, in order. When none is
 * queued, it sends the request to the transport that it wraps, or it fails with an [IOException]
 * when it wraps none. It keeps every request, and it can fail the next calls on purpose.
 */
class ZitadelScriptedTransport(private val next: ZitadelHttp? = null) : ZitadelHttp {
    private val queue = ArrayDeque<ZitadelHttpResponse>()
    private val sent = ArrayList<ZitadelHttpRequest>()
    private var failures = 0

    /**
     * Makes the next [count] calls fail with an [IOException], before any queued answer is used.
     */
    @Synchronized
    fun failNext(count: Int) {
        failures = count
    }

    /**
     * Queues one answer for a later call. It returns this transport, so several answers can be
     * chained.
     */
    @Synchronized
    fun answer(response: ZitadelHttpResponse): ZitadelScriptedTransport {
        queue.add(response)
        return this
    }

    /** The requests that were sent to this transport, in the order they were sent. */
    @Synchronized fun requests(): List<ZitadelHttpRequest> = sent.toList()

    /**
     * Records the request, then fails, answers from the queue, or forwards to the wrapped
     * transport. It throws an [IOException] on a scripted failure or when there is nothing to
     * answer with.
     */
    @Synchronized
    @Throws(IOException::class)
    override fun send(request: ZitadelHttpRequest, timeout: Duration): ZitadelHttpResponse {
        sent.add(request)
        if (failures > 0) {
            failures--
            throw IOException("scripted network failure")
        }
        val queued: ZitadelHttpResponse? = queue.poll()
        if (queued != null) {
            return queued
        }
        if (next == null) {
            throw IOException("No answer is queued.")
        }
        return next.send(request, timeout)
    }
}
