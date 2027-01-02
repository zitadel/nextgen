package com.zitadel.auth.token

import com.zitadel.auth.credential.ZitadelAccessToken
import com.zitadel.auth.failure.ZitadelAuthException
import com.zitadel.auth.internal.Urls
import com.zitadel.auth.port.ZitadelHttp
import com.zitadel.auth.port.ZitadelHttpRequest
import com.zitadel.auth.port.ZitadelHttpResponse
import com.zitadel.auth.proof.ZitadelDPoPSender
import com.zitadel.auth.proof.ZitadelProofSender
import java.net.URI
import java.time.Duration
import java.util.concurrent.ConcurrentHashMap

/**
 * A transport that adds the token to requests for the allowed origins only. Without origins, the
 * first request names the one origin. A request to any other origin goes to the transport as it is,
 * with no token and no proof. A request to an allowed origin must be secure, and a DPoP proof is
 * retried once with the nonce that the server asks for. The transport below never follows
 * redirects.
 */
class ZitadelAuthorizedClient(
    private val source: ZitadelTokenSource,
    private val transport: ZitadelHttp,
    private val proof: ZitadelProofSender?,
    origins: List<String>,
) : ZitadelHttp {
    private val allowed: MutableSet<String> = ConcurrentHashMap.newKeySet<String>()
    private val nonces: ConcurrentHashMap<String, String> = ConcurrentHashMap()

    init {
        allowed.addAll(origins.map { Urls.origin(URI.create(it)) })
    }

    /**
     * A client for the allowed origins, with the proof of the source. Pass no origins to allow the
     * origin of the first request.
     */
    constructor(
        source: ZitadelTokenSource,
        transport: ZitadelHttp,
        vararg origins: String,
    ) : this(source, transport, null, origins.toList())

    /**
     * Sends the request with the token of the source when its origin is allowed, and with the
     * request as it is otherwise. A secure check and a proof for a DPoP token are made on each
     * allowed request.
     */
    override fun send(request: ZitadelHttpRequest, timeout: Duration): ZitadelHttpResponse {
        val origin = Urls.origin(request.url)
        synchronized(allowed) {
            if (allowed.isEmpty()) {
                allowed.add(origin)
            }
        }
        if (origin !in allowed) {
            return transport.send(request, timeout)
        }
        if (!Urls.isSecure(request.url.toString())) {
            throw ZitadelAuthException.config("resource")
        }
        val token = source.token()
        val sender = proof ?: source.proof()
        if (sender is ZitadelDPoPSender) {
            val response = attempt(sender, request, token, origin, timeout)
            val asks =
                response.status == 401 &&
                    response.header("dpop-nonce") != null &&
                    ASKS.containsMatchIn(response.header("www-authenticate").toString())
            return if (asks) attempt(sender, request, token, origin, timeout) else response
        }
        val out =
            if (sender == null) {
                request.withHeader("authorization", "Bearer " + token.reveal())
            } else {
                sender.prove(request, token, null)
            }
        return transport.send(out, timeout)
    }

    private fun attempt(
        sender: ZitadelProofSender,
        request: ZitadelHttpRequest,
        token: ZitadelAccessToken,
        origin: String,
        timeout: Duration,
    ): ZitadelHttpResponse {
        val response = transport.send(sender.prove(request, token, nonces[origin]), timeout)
        val nonce = response.header("dpop-nonce")
        if (nonce != null && nonce.isNotEmpty()) {
            nonces[origin] = nonce
        }
        return response
    }

    companion object {
        private val ASKS = Regex("(?:^|[ ,])error=(?:\"use_dpop_nonce\"|use_dpop_nonce(?![\\w-]))")
    }
}
