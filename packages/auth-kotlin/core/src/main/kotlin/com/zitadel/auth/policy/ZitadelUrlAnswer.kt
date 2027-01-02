package com.zitadel.auth.policy

/**
 * The page of a URL question was opened by its user. [complete] records the answer, so that the
 * tool that asked can be called again and finds it. It refuses with a callback error when the
 * question has expired.
 */
fun interface ZitadelUrlAnswer {
    /** Records that the user answered the question. */
    fun complete()
}
