package com.zitadel.auth.port

import com.zitadel.auth.failure.ZitadelAuthException
import com.zitadel.auth.internal.Deadline
import java.io.Closeable
import java.io.IOException
import java.io.InputStream
import java.net.http.HttpClient
import java.net.http.HttpRequest
import java.net.http.HttpResponse
import java.time.Duration
import java.util.Locale
import java.util.concurrent.atomic.AtomicReference

private val RESTRICTED_HEADERS = setOf("connection", "content-length", "expect", "host", "upgrade")

/**
 * The transport on `java.net.http`. It never follows a redirect, it reads an answer of at most
 * [ZitadelHttp.MAX_ANSWER] bytes, and it cuts off an exchange at the timeout, including a body that
 * trickles in slowly.
 */
class ZitadelJdkHttp(private val client: HttpClient) : ZitadelHttp {
    init {
        if (client.followRedirects() != HttpClient.Redirect.NEVER) {
            throw ZitadelAuthException.config("http")
        }
    }

    /** A transport with a client that never follows a redirect. */
    constructor() : this(HttpClient.newBuilder().followRedirects(HttpClient.Redirect.NEVER).build())

    /**
     * The whole answer within [timeout]. An answer larger than [ZitadelHttp.MAX_ANSWER] throws an
     * [IOException], and a deadline that passes throws an [java.io.InterruptedIOException].
     */
    @Throws(IOException::class)
    override fun send(request: ZitadelHttpRequest, timeout: Duration): ZitadelHttpResponse {
        val sent =
            client.sendAsync(
                outgoing(request).timeout(timeout).build(),
                HttpResponse.BodyHandlers.ofInputStream(),
            )
        val reading = AtomicReference<InputStream?>()
        val abort = Closeable {
            sent.cancel(true)
            reading.get()?.close()
        }
        return Deadline.within(timeout, abort) {
            val response = sent.get()
            response.body().use { input ->
                reading.set(input)
                whole(response, input)
            }
        }
    }

    /**
     * The body of a 200 answer goes to [reader] while the server writes it, with no size limit and
     * no limit of time after the headers. Any other answer is read in full within [timeout] and
     * returned, and the reader is not called.
     */
    @Throws(IOException::class)
    override fun stream(
        request: ZitadelHttpRequest,
        timeout: Duration,
        reader: (ZitadelHttpResponse, InputStream) -> Unit,
    ): ZitadelHttpResponse {
        val sent =
            client.sendAsync(outgoing(request).build(), HttpResponse.BodyHandlers.ofInputStream())
        val response = Deadline.within(timeout, Closeable { sent.cancel(true) }) { sent.get() }
        return response.body().use { input ->
            if (response.statusCode() != 200) {
                Deadline.within(timeout, input) { whole(response, input) }
            } else {
                val head = ZitadelHttpResponse(response.statusCode(), headers(response), null)
                reader(head, input)
                head
            }
        }
    }

    private fun outgoing(request: ZitadelHttpRequest): HttpRequest.Builder {
        val publisher =
            if (request.body.isEmpty()) {
                HttpRequest.BodyPublishers.noBody()
            } else {
                HttpRequest.BodyPublishers.ofByteArray(request.body)
            }
        val builder = HttpRequest.newBuilder(request.url).method(request.method, publisher)
        request.headers.forEach { (name, values) ->
            if (name.lowercase(Locale.ROOT) !in RESTRICTED_HEADERS) {
                for (value in values) {
                    builder.header(name, value)
                }
            }
        }
        return builder
    }

    private fun whole(
        response: HttpResponse<InputStream>,
        input: InputStream,
    ): ZitadelHttpResponse {
        val body = input.readNBytes(ZitadelHttp.MAX_ANSWER + 1)
        if (body.size > ZitadelHttp.MAX_ANSWER) {
            throw IOException("the answer is too large")
        }
        return ZitadelHttpResponse(response.statusCode(), headers(response), body)
    }

    private fun headers(response: HttpResponse<InputStream>): Map<String, List<String>> =
        response
            .headers()
            .map()
            .filterKeys { !it.startsWith(":") }
            .mapValues { (_, values) -> values.toList() }
}
