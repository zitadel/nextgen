package com.zitadel.auth.grant

import com.zitadel.auth.failure.ZitadelAuthException
import com.zitadel.auth.identifier.ZitadelScope
import com.zitadel.auth.internal.Json
import com.zitadel.auth.internal.Params
import com.zitadel.auth.jose.ZitadelJwt
import com.zitadel.auth.jose.ZitadelSigner
import com.zitadel.auth.port.ZitadelClock
import java.util.UUID

/**
 * The JWT bearer grant of RFC 7523. It signs a short-lived assertion for the subject, valid for
 * sixty seconds, with a new random ID so that no assertion is sent twice. A missing signer or
 * subject is refused with a configuration error for the field `assertion`.
 */
class ZitadelAssertionGrant(
    val signer: ZitadelSigner?,
    val subject: String?,
    val audience: String?,
    val scopes: List<ZitadelScope>?,
    val clock: ZitadelClock?,
) : ZitadelGrant {
    /** The form of the bearer grant with the signed assertion and the scopes. */
    override fun parameters(): Params {
        if (signer == null || subject == null || subject.isEmpty()) {
            throw ZitadelAuthException.config("assertion")
        }
        val now = (clock ?: ZitadelClock.SYSTEM).now().epochSecond
        val assertion =
            ZitadelJwt()
                .sign(
                    Json.of(
                        "iss",
                        subject,
                        "sub",
                        subject,
                        "aud",
                        audience,
                        "iat",
                        now,
                        "exp",
                        now + 60,
                        "jti",
                        UUID.randomUUID().toString(),
                    ),
                    signer,
                )
        return ZitadelGrant.params(
            scopes,
            emptyList(),
            "grant_type",
            "urn:ietf:params:oauth:grant-type:jwt-bearer",
            "assertion",
            assertion,
        )
    }
}
