package com.zitadel.auth.client

import com.zitadel.auth.failure.ZitadelAuthException
import com.zitadel.auth.failure.ZitadelErrorCode
import com.zitadel.auth.internal.Deadline
import com.zitadel.auth.internal.Urls
import com.zitadel.auth.port.ZitadelHttp
import com.zitadel.auth.port.ZitadelHttpRequest
import com.zitadel.auth.port.ZitadelHttpResponse
import java.io.ByteArrayOutputStream
import java.io.Closeable
import java.io.IOException
import java.io.InputStream
import java.net.InetAddress
import java.net.InetSocketAddress
import java.net.Socket
import java.net.UnknownHostException
import java.nio.charset.StandardCharsets
import java.time.Duration
import java.util.Locale
import java.util.concurrent.atomic.AtomicBoolean
import java.util.concurrent.atomic.AtomicReference
import javax.net.ssl.SSLParameters
import javax.net.ssl.SSLSocket
import javax.net.ssl.SSLSocketFactory

/**
 * One HTTPS request to the address that was checked, so that a second DNS answer cannot move the
 * connection to a private network. It follows no redirect and uses no proxy, it reads an answer of
 * at most one megabyte within the timeout, and it refuses every address that is not public. It is
 * used for the addresses that a remote document named, when the application has no transport of its
 * own. It is not part of the public API.
 */
internal class CheckedHttp : ZitadelHttp {
    override fun send(request: ZitadelHttpRequest, timeout: Duration): ZitadelHttpResponse {
        val deadline = System.nanoTime() + timeout.toNanos()
        val plain = Socket()
        return Deadline.within(timeout, plain) {
            read(exchange(plain, request, timeout), request.method, deadline)
        }
    }

    override fun stream(
        request: ZitadelHttpRequest,
        timeout: Duration,
        reader: (ZitadelHttpResponse, InputStream) -> Unit,
    ): ZitadelHttpResponse {
        val deadline = System.nanoTime() + timeout.toNanos()
        val streaming = AtomicBoolean()
        return Socket().use { plain ->
            val abort = Closeable { if (!streaming.get()) plain.close() }
            val answer = AtomicReference<InputStream?>()
            val found =
                Deadline.within(timeout, abort) {
                    val input = exchange(plain, request, timeout)
                    val head = head(input)
                    if (head.status != 200) {
                        return@within rest(input, request.method, head, deadline)
                    }
                    answer.set(input)
                    streaming.set(true)
                    ZitadelHttpResponse(head.status, head.headers, null)
                }
            val streamed = answer.get()
            if (found.status == 200 && streamed != null) {
                plain.soTimeout = 0
                reader(found, body(streamed, found.headers, plain))
            }
            found
        }
    }

    private fun exchange(
        plain: Socket,
        request: ZitadelHttpRequest,
        timeout: Duration,
    ): InputStream {
        val url = request.url
        if (!"https".equals(url.scheme, ignoreCase = true)) {
            throw refused()
        }
        val host = (url.host ?: throw refused()).replace(Regex("^\\[|]$"), "")
        val port = if (url.port < 0) 443 else url.port
        val millis = timeout.toMillis().coerceIn(1L, Int.MAX_VALUE.toLong()).toInt()
        plain.connect(InetSocketAddress(publicAddress(host), port), millis)
        plain.soTimeout = millis
        val socket =
            (SSLSocketFactory.getDefault() as? SSLSocketFactory ?: throw refused()).createSocket(
                plain,
                host,
                port,
                true,
            ) as? SSLSocket ?: throw refused()
        val parameters: SSLParameters = socket.sslParameters
        parameters.endpointIdentificationAlgorithm = "HTTPS"
        socket.sslParameters = parameters
        val query = if (url.rawQuery == null) "" else "?" + url.rawQuery
        val authority = Urls.host(url) ?: throw refused()
        val head =
            StringBuilder(request.method)
                .append(' ')
                .append(Urls.path(url))
                .append(query)
                .append(" HTTP/1.1\r\nhost: ")
                .append(authority)
                .append("\r\nconnection: close\r\naccept-encoding: identity\r\n")
        for ((key, values) in request.headers) {
            val name = key.lowercase(Locale.ROOT)
            if (name in SKIPPED_HEADERS) {
                continue
            }
            for (value in values) {
                if ((name + value).any { it == '\r' || it == '\n' || it == '\u0000' }) {
                    throw refused()
                }
                head.append(name).append(": ").append(value).append("\r\n")
            }
        }
        val body = request.body
        head.append("content-length: ").append(body.size).append("\r\n\r\n")
        socket.outputStream.write(head.toString().toByteArray(StandardCharsets.ISO_8859_1))
        socket.outputStream.write(body)
        socket.outputStream.flush()
        return socket.inputStream
    }

    private class Head(val status: Int, val headers: Map<String, List<String>>)

    companion object {
        private val SKIPPED_HEADERS =
            setOf("host", "connection", "content-length", "accept-encoding", "transfer-encoding")

        private val CHUNK_SIZE = Regex("[0-9a-fA-F]{1,7}")

        private val LENGTH = Regex("\\d{1,15}")

        private const val LINE_LIMIT = 16_384

        private fun refused(): ZitadelAuthException =
            ZitadelAuthException(ZitadelErrorCode.SERVER_REFUSED)

        /**
         * The first address of a host whose every address is public. A host that does not resolve,
         * or that has any address which is not public, is refused with a server refusal.
         */
        fun publicAddress(host: String): InetAddress {
            val found =
                try {
                    InetAddress.getAllByName(host)
                } catch (ignored: UnknownHostException) {
                    throw refused()
                }
            for (one in found) {
                if (PrivateAddresses.isPrivate(one.hostAddress.replace(Regex("%.*\$"), ""))) {
                    throw refused()
                }
            }
            if (found.isEmpty()) {
                throw refused()
            }
            return found[0]
        }

        /**
         * The body of a streamed answer without a limit of size. A chunked body is joined from its
         * chunks, and closing the stream closes the connection. A cut-off answer throws an
         * [IOException].
         */
        fun body(
            input: InputStream,
            headers: Map<String, List<String>>,
            connection: Closeable,
        ): InputStream {
            val chunked = chunked(headers)
            return object : InputStream() {
                private var left = 0
                private var started = false
                private var ended = false

                override fun read(): Int {
                    val one = ByteArray(1)
                    return if (read(one, 0, 1) < 0) -1 else one[0].toInt() and 0xff
                }

                override fun read(buffer: ByteArray, offset: Int, length: Int): Int {
                    if (!chunked) {
                        return input.read(buffer, offset, length)
                    }
                    if (ended) {
                        return -1
                    }
                    if (left == 0) {
                        if (started) {
                            line(input)
                        }
                        started = true
                        left = chunk(input)
                        if (left == 0) {
                            ended = true
                            return -1
                        }
                    }
                    val read = input.read(buffer, offset, minOf(length, left))
                    if (read < 0) {
                        throw IOException("The answer is cut off.")
                    }
                    left -= read
                    return read
                }

                override fun close() {
                    connection.close()
                }
            }
        }

        private fun chunked(headers: Map<String, List<String>>): Boolean =
            headers["transfer-encoding"]
                .orEmpty()
                .joinToString(",")
                .lowercase(Locale.ROOT)
                .contains("chunked")

        private fun chunk(input: InputStream): Int {
            val size = line(input).split(";", limit = 2)[0].trim { Character.isWhitespace(it) }
            if (!size.matches(CHUNK_SIZE)) {
                throw IOException("Not a chunk.")
            }
            return size.toInt(16)
        }

        private fun line(input: InputStream): String {
            val out = StringBuilder()
            var c = input.read()
            while (c != '\n'.code) {
                if (c < 0 || out.length > LINE_LIMIT) {
                    throw IOException("The answer is cut off.")
                }
                if (c != '\r'.code) {
                    out.append(c.toChar())
                }
                c = input.read()
            }
            return out.toString()
        }

        private fun copy(
            input: InputStream,
            out: ByteArrayOutputStream,
            length: Long,
            deadline: Long,
        ) {
            val buffer = ByteArray(8192)
            var left = length
            while (left != 0L) {
                val want = if (left < 0) buffer.size else minOf(buffer.size.toLong(), left).toInt()
                val read = input.read(buffer, 0, want)
                if (read < 0) {
                    if (left > 0) {
                        throw IOException("The answer is cut off.")
                    }
                    return
                }
                out.write(buffer, 0, read)
                if (left > 0) {
                    left -= read
                }
                if (out.size() > ZitadelHttp.MAX_ANSWER || System.nanoTime() > deadline) {
                    throw IOException("The answer is too large or too slow.")
                }
            }
        }

        private fun read(input: InputStream, method: String, deadline: Long): ZitadelHttpResponse =
            rest(input, method, head(input), deadline)

        private fun head(input: InputStream): Head {
            var status = 0
            val headers = LinkedHashMap<String, MutableList<String>>()
            do {
                val first = line(input).split(" ", limit = 3)
                if (first.size < 2 || !first[1].matches(Regex("\\d{3}"))) {
                    throw IOException("Not an HTTP answer.")
                }
                status = first[1].toInt()
                headers.clear()
                var count = 0
                var header = line(input)
                while (header.isNotEmpty()) {
                    val colon = header.indexOf(':')
                    count += 1
                    if (colon < 1 || count > 200) {
                        throw IOException("Not an HTTP answer.")
                    }
                    headers
                        .getOrPut(header.substring(0, colon).lowercase(Locale.ROOT)) { ArrayList() }
                        .add(header.substring(colon + 1).trim { Character.isWhitespace(it) })
                    header = line(input)
                }
            } while (status < 200)
            return Head(status, headers)
        }

        private fun rest(
            input: InputStream,
            method: String,
            head: Head,
            deadline: Long,
        ): ZitadelHttpResponse {
            val status = head.status
            val headers = head.headers
            val body = ByteArrayOutputStream()
            if (method != "HEAD" && status != 204 && status != 304) {
                if (chunked(headers)) {
                    while (true) {
                        val length = chunk(input)
                        if (length == 0) {
                            break
                        }
                        copy(input, body, length.toLong(), deadline)
                        line(input)
                    }
                } else {
                    val length = headers["content-length"]?.firstOrNull()
                    if (length != null && !length.matches(LENGTH)) {
                        throw IOException("Not a length.")
                    }
                    copy(input, body, length?.toLong() ?: -1L, deadline)
                }
            }
            return ZitadelHttpResponse(status, headers, body.toByteArray())
        }
    }
}
