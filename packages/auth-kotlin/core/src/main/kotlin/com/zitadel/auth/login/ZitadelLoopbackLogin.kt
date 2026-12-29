package com.zitadel.auth.login

import com.sun.net.httpserver.HttpExchange
import com.sun.net.httpserver.HttpServer
import com.zitadel.auth.failure.ZitadelAuthException
import com.zitadel.auth.failure.ZitadelErrorCode
import com.zitadel.auth.grant.ZitadelTokenSet
import com.zitadel.auth.internal.Bytes
import com.zitadel.auth.internal.Params
import java.io.IOException
import java.net.InetAddress
import java.net.InetSocketAddress
import java.time.Duration
import java.util.concurrent.CompletableFuture
import java.util.concurrent.ExecutionException
import java.util.concurrent.TimeUnit
import java.util.concurrent.TimeoutException
import java.util.concurrent.atomic.AtomicReference

/**
 * A login for a command line tool. The browser returns to a port on the loopback address, so the
 * tool needs no public address. [login] starts a server on 127.0.0.1 with a free port, shows the
 * address to the user through the open function, and waits for the callback with the state of the
 * attempt. Requests to other paths, or with another state, do not end the login. A login that does
 * not return in time is refused with `try_again`.
 */
class ZitadelLoopbackLogin(
    private val login: ZitadelLogin,
) {
    /** A login with no options that waits five minutes for the browser to return. */
    fun login(open: (String) -> Unit): ZitadelTokenSet =
        login(open, ZitadelLoginStartOptions.builder().build(), Duration.ofMinutes(5))

    /**
     * A login with the given options. The open function receives the address to show to the user. A
     * failure of the open function is refused with `login_refused`, and a callback that does not
     * arrive within [wait] is refused with `try_again`. The server is stopped on every outcome.
     */
    fun login(
        open: (String) -> Unit,
        request: ZitadelLoginStartOptions,
        wait: Duration,
    ): ZitadelTokenSet {
        val answered = CompletableFuture<Params>()
        val expected = AtomicReference<String?>(null)
        val server: HttpServer =
            try {
                HttpServer.create(InetSocketAddress(InetAddress.getByName("127.0.0.1"), 0), 0)
            } catch (e: IOException) {
                throw ZitadelAuthException(ZitadelErrorCode.TRY_AGAIN, e)
            }
        server.createContext("/") { exchange ->
            try {
                answer(exchange, expected, answered)
            } finally {
                exchange.close()
            }
        }
        server.start()
        try {
            val redirectUrl = "http://127.0.0.1:" + server.address.port + "/callback"
            val prepared = login.prepare(request, redirectUrl)
            expected.set(prepared.attempt.state)
            try {
                open(prepared.location.toString())
            } catch (e: RuntimeException) {
                throw ZitadelAuthException(ZitadelErrorCode.LOGIN_REFUSED, e)
            }
            val params = answered.get(wait.toMillis(), TimeUnit.MILLISECONDS)
            return login.accept(params, prepared.attempt, redirectUrl).set
        } catch (e: TimeoutException) {
            throw ZitadelAuthException(ZitadelErrorCode.TRY_AGAIN, e)
        } catch (e: ExecutionException) {
            throw ZitadelAuthException(ZitadelErrorCode.TRY_AGAIN, e)
        } catch (e: InterruptedException) {
            Thread.currentThread().interrupt()
            throw ZitadelAuthException(ZitadelErrorCode.TRY_AGAIN, e)
        } finally {
            server.stop(0)
        }
    }

    private fun answer(
        exchange: HttpExchange,
        expected: AtomicReference<String?>,
        answered: CompletableFuture<Params>,
    ) {
        val params = Params.parse(exchange.requestURI.rawQuery)
        val state = expected.get()
        if (
            exchange.requestURI.path != "/callback" || state == null || state != params.get("state")
        ) {
            exchange.sendResponseHeaders(404, -1L)
            return
        }
        val body = Bytes.utf8("You can close this window and return to the terminal.\n")
        exchange.responseHeaders.set("content-type", "text/plain")
        exchange.sendResponseHeaders(200, body.size.toLong())
        exchange.responseBody.write(body)
        answered.complete(params)
    }
}
