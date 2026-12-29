package com.zitadel.auth.dialect

import com.zitadel.auth.failure.ZitadelAuthException
import com.zitadel.auth.identifier.ZitadelAudience
import com.zitadel.auth.identifier.ZitadelIssuer

/**
 * What a verified token must name: its issuer, one of its audiences and, when it is set, its `typ`
 * header. It is the expectation that a verifier checks each token against. The audiences are
 * copied, so that a later change of the list given does not change the expectation. An expectation
 * with no audience throws a `config_invalid` error for the field `expectation`, so that a token is
 * never accepted for an empty set of audiences.
 */
class ZitadelExpectation(
    val issuer: ZitadelIssuer,
    audiences: List<ZitadelAudience>,
    val tokenType: String?,
) {
    val audiences: List<ZitadelAudience> = audiences.toList()

    init {
        if (audiences.isEmpty()) {
            throw ZitadelAuthException.config("expectation")
        }
    }

    /**
     * An expectation with the issuer and the given audiences, and no token type. It is the same as
     * the primary constructor with a null token type, so the same check applies.
     */
    constructor(
        issuer: ZitadelIssuer,
        vararg audiences: ZitadelAudience,
    ) : this(issuer, audiences.asList(), null)
}
