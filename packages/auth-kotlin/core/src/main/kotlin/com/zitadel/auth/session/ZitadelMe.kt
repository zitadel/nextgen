package com.zitadel.auth.session

/**
 * Reads about the signed-in user of the hosted mode. Each read returns the parsed JSON answer of
 * the identity server, which is a map, a list, a string, a number, a boolean or null. A read that
 * the server refuses throws an [com.zitadel.auth.failure.ZitadelAuthException].
 */
class ZitadelMe internal constructor(private val reader: Reader) {
    /**
     * One read of the server, given the path under the API, whether the read is in the project, and
     * the query that is sent with it.
     */
    internal fun interface Reader {
        fun read(path: String, inProject: Boolean, query: Map<String, String>): Any?
    }

    /** The profile of the user. */
    fun profile(query: Map<String, String>): Any? = reader.read("users/me", true, query)

    /** The schema of the user profile. */
    fun userSchema(query: Map<String, String>): Any? = reader.read("users/me/schema", true, query)

    /** The details of the session of the user. */
    fun sessionDetails(query: Map<String, String>): Any? = reader.read("sessions/me", true, query)

    /** The sessions of the user. */
    fun sessions(query: Map<String, String>): Any? = reader.read("users/me/sessions", true, query)

    /** The passkeys of the user. */
    fun passkeys(query: Map<String, String>): Any? = reader.read("users/me/passkeys", true, query)

    /** The identity links of the user. */
    fun identityLinks(query: Map<String, String>): Any? =
        reader.read("users/me/identity_links", true, query)

    /** The consents that the user has given. */
    fun consents(query: Map<String, String>): Any? = reader.read("users/me/consents", true, query)

    /** The state of the password of the user. */
    fun passwordState(query: Map<String, String>): Any? =
        reader.read("users/me/password", true, query)

    /**
     * The personal access tokens of the user. They are read from the platform, not from the
     * project.
     */
    fun accessTokens(query: Map<String, String>): Any? =
        reader.read("users/me/personal_access_tokens", false, query)

    /** The teams of the user. */
    fun teams(query: Map<String, String>): Any? = reader.read("users/me/teams", true, query)
}
