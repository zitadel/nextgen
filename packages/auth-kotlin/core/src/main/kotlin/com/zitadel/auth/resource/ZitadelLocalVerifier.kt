package com.zitadel.auth.resource

import com.zitadel.auth.credential.ZitadelAccessToken
import com.zitadel.auth.dialect.ZitadelDialect
import com.zitadel.auth.dialect.ZitadelExpectation
import com.zitadel.auth.dialect.ZitadelPrincipal
import com.zitadel.auth.dialect.ZitadelTokenVerifier
import com.zitadel.auth.failure.ZitadelAuthException
import com.zitadel.auth.failure.ZitadelErrorCode
import com.zitadel.auth.internal.Bytes
import com.zitadel.auth.internal.Json
import com.zitadel.auth.jose.ZitadelJwt
import com.zitadel.auth.jose.ZitadelJwtExpectation
import com.zitadel.auth.jose.ZitadelPublicKey
import com.zitadel.auth.telemetry.ZitadelAttributes
import com.zitadel.auth.telemetry.ZitadelTelemetry
import java.util.Locale

/**
 * Verifies an access token that is a JWT with the keys of the issuer. The keys are read once for
 * each verification, from the supplier given, and a function of the key identifier returns the keys
 * that may verify the signature. The token type of the expectation, or the access token type of the
 * token itself, is checked before the signature, so that an ID token or a logout token is refused
 * as `token_invalid` and is never taken for an access token. The JWT and the telemetry may be null,
 * which gives the defaults of the library.
 */
class ZitadelLocalVerifier(
    private val keys: () -> (String?) -> List<ZitadelPublicKey>,
    private val dialect: ZitadelDialect,
    jwt: ZitadelJwt?,
    telemetry: ZitadelTelemetry?,
) : ZitadelTokenVerifier {
    private val jwt: ZitadelJwt = jwt ?: ZitadelJwt()
    private val telemetry: ZitadelTelemetry = telemetry ?: ZitadelTelemetry.NONE

    /**
     * The principal of a JWT that is signed with a key of the issuer, that is not expired, and that
     * names the issuer and one of the audiences of the expectation. A token that is not an access
     * token, or that fails any of these checks, throws a `token_invalid` or `token_expired` error.
     */
    override fun verify(token: ZitadelAccessToken, want: ZitadelExpectation): ZitadelPrincipal {
        val found = keys()
        requireAccessToken(token.reveal(), want.tokenType)
        return telemetry.observe(ZitadelAttributes.SPAN_TOKEN_VERIFY, mutableMapOf()) { _ ->
            val claims =
                jwt.verify(
                    token.reveal(),
                    found,
                    ZitadelJwtExpectation.of(
                        want.issuer.value,
                        *want.audiences.map { it.value }.toTypedArray(),
                    ),
                )
            dialect.principal(claims, token)
        }
    }

    companion object {
        /**
         * Refuses a token whose `typ` header does not name the wanted token type, or, when no type
         * is wanted, a token that is neither an `at+jwt` nor a JWT that carries the claims of an
         * access token and no claim of an ID token or a logout token. It throws `token_invalid` for
         * a token that is not a JWT at all, so that the signature of a token is never checked for
         * the wrong kind.
         */
        internal fun requireAccessToken(token: String, want: String?) {
            val claims = ZitadelJwt.peek(token)
            val header: Map<String, Any?> =
                try {
                    Json.`object`(Bytes.strictUtf8(Bytes.fromBase64Url(token.substringBefore('.'))))
                } catch (ignored: IllegalArgumentException) {
                    throw ZitadelAuthException(ZitadelErrorCode.TOKEN_INVALID)
                }
            val type = name(header["typ"])
            val access =
                if (want != null) {
                    type == name(want)
                } else {
                    type == "at+jwt" ||
                        ((type == "jwt" || type.isEmpty()) &&
                            listOf("nonce", "at_hash", "sid", "azp", "events").none {
                                claims.values.containsKey(it)
                            } &&
                            claims.values["jti"] is String)
                }
            if (!access) {
                throw ZitadelAuthException(ZitadelErrorCode.TOKEN_INVALID)
            }
        }

        internal fun name(value: Any?): String =
            value?.toString()?.lowercase(Locale.ROOT)?.replaceFirst(Regex("^application/"), "")
                ?: ""
    }
}
