package com.zitadel.auth.guard

import com.zitadel.auth.failure.ZitadelAuthException
import com.zitadel.auth.failure.ZitadelChallenge
import com.zitadel.auth.failure.ZitadelErrorCode
import com.zitadel.auth.failure.ZitadelProblem
import com.zitadel.auth.port.ZitadelHttpResponse

/**
 * The request is refused with a status and a code. The headers hold the `WWW-Authenticate`
 * challenges and any header that the refusal sends, the problem is the RFC 9457 body when the
 * problem details are on, and the cause is the library error behind the refusal, or null. A refusal
 * never proceeds.
 */
class ZitadelRefuse(
    val status: Int,
    val code: ZitadelErrorCode,
    val headers: Map<String, List<String>>,
    val problem: ZitadelProblem?,
    val cause: Throwable?,
) : ZitadelGuardResult {
    /**
     * The HTTP response of this refusal. A status below 400 is written as 500, so that a refusal is
     * never a success, and the headers are added in their order, one value at a time.
     */
    fun toResponse(): ZitadelHttpResponse {
        var response =
            problem?.toResponse() ?: ZitadelHttpResponse.of(if (status < 400) 500 else status)
        for ((name, values) in headers) {
            for (value in values) {
                response = response.addHeader(name, value)
            }
        }
        return response
    }

    /** The kind of this result, which is `refuse`. */
    override fun kind(): String = "refuse"

    companion object {
        /**
         * A refusal with a status and a code, and no challenge, no header, no problem details and
         * no cause.
         */
        fun of(status: Int, code: ZitadelErrorCode): ZitadelRefuse =
            of(status, code, emptyList(), emptyMap(), false, null)

        /**
         * A refusal with its challenges, its headers, its problem details and its cause. Each
         * challenge is added as a `www-authenticate` header in its order, after the headers given.
         * When the problem details are on, the body is an RFC 9457 problem with the code as its
         * title. A status outside 400 to 599 with problem details is refused with a configuration
         * error for the field `status`.
         */
        fun of(
            status: Int,
            code: ZitadelErrorCode,
            challenges: List<ZitadelChallenge>,
            headers: Map<String, String>,
            problemDetails: Boolean,
            cause: Throwable?,
        ): ZitadelRefuse {
            val out = LinkedHashMap<String, MutableList<String>>()
            for ((name, value) in headers) {
                out[name] = mutableListOf(value)
            }
            for (challenge in challenges) {
                out.getOrPut("www-authenticate") { mutableListOf() }.add(challenge.toString())
            }
            val problem = if (problemDetails) ZitadelProblem(code.wire(), status) else null
            return ZitadelRefuse(status, code, out, problem, cause)
        }

        /**
         * The refusal of a library error. A temporary error is refused with 429 when the server
         * asked for a slower pace, and with 503 otherwise, and it carries a `retry-after` header of
         * five seconds. Any other error keeps its own status and code. The error is the cause of
         * the refusal, and its message is never sent.
         */
        fun from(error: Throwable, problemDetails: Boolean): ZitadelRefuse {
            if (error !is ZitadelAuthException) {
                throw error
            }
            return if (error.temporary()) {
                of(
                    if (error.httpStatus() == 429) 429 else 503,
                    error.code(),
                    emptyList(),
                    mapOf("retry-after" to "5"),
                    problemDetails,
                    error,
                )
            } else {
                of(error.httpStatus(), error.code(), emptyList(), emptyMap(), problemDetails, error)
            }
        }
    }
}
