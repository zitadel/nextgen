package com.zitadel.auth.guard

import com.zitadel.auth.dialect.ZitadelExpectation
import com.zitadel.auth.dialect.ZitadelPrincipalKind
import com.zitadel.auth.identifier.ZitadelResourceUrl
import com.zitadel.auth.proof.ZitadelProofChecker

/**
 * The options of an API route, which refuses with a status and no redirect. Every member may be
 * null, and [problemDetails] makes the refusals answer with an RFC 9457 body. A route that names a
 * caller kind, an expectation or proof checkers is an API route, and a route that names none is a
 * login route. A proof address on its own is refused.
 */
data class ZitadelRejectOptions(
    val callers: List<ZitadelPrincipalKind>?,
    val expectation: ZitadelExpectation?,
    val proofAddress: ZitadelResourceUrl?,
    val proofs: List<ZitadelProofChecker>?,
    val problemDetails: Boolean,
) {
    /**
     * True when the options make an API route, so that a guard built with them refuses and never
     * redirects.
     */
    internal fun api(): Boolean = callers != null || expectation != null || proofs != null

    companion object {
        /**
         * Options with every member null and no problem details, which is the default of the
         * library.
         */
        fun none(): ZitadelRejectOptions = ZitadelRejectOptions(null, null, null, null, false)

        /**
         * Options for an API route that accepts the tokens of the expectation from the given
         * callers. With no caller given, the callers are the library default, which is a user.
         */
        fun of(
            expectation: ZitadelExpectation,
            vararg callers: ZitadelPrincipalKind,
        ): ZitadelRejectOptions =
            ZitadelRejectOptions(
                if (callers.isEmpty()) null else callers.toList(),
                expectation,
                null,
                null,
                false,
            )
    }
}
