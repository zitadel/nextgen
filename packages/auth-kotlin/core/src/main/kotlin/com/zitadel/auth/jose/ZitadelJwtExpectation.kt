package com.zitadel.auth.jose

/**
 * What [ZitadelJwt.verify] requires of a token. A null issuer, a null audience list or a null type
 * list is not checked, and [requireExpiry] says whether a token without `exp` is refused. Each
 * check is made on the token that is verified and never on a copy of it.
 */
data class ZitadelJwtExpectation(
    val issuer: String?,
    val audiences: List<String>?,
    val types: List<String>?,
    val requireExpiry: Boolean,
) {
    /**
     * The factories of an expectation. They build the common cases, and the copies are made with
     * the methods of the class.
     */
    companion object {
        /**
         * An expectation with no issuer, no audience and no type, and with the expiry time
         * required.
         */
        fun any(): ZitadelJwtExpectation = ZitadelJwtExpectation(null, null, null, true)

        /**
         * An expectation for the issuer and the audiences, with the expiry time required. With no
         * audience the audience is not checked.
         */
        fun of(issuer: String?, vararg audiences: String): ZitadelJwtExpectation =
            ZitadelJwtExpectation(
                issuer,
                if (audiences.isEmpty()) null else audiences.toList(),
                null,
                true,
            )
    }

    /**
     * A copy that accepts only the given media types of the header `typ`, compared without case and
     * without the `application/` prefix.
     */
    fun withTypes(vararg value: String): ZitadelJwtExpectation = copy(types = value.toList())

    /**
     * A copy that accepts a token without an expiry time. A token that has one is still checked
     * against it.
     */
    fun expiryOptional(): ZitadelJwtExpectation = copy(requireExpiry = false)
}
