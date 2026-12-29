package com.zitadel.auth.policy

/**
 * Something only the user can do, on a page of this server. [path] is the page, [message] is what
 * the user reads, and [ttlSeconds] is how long the question lasts, which is 600 when it is null and
 * at most 3600. A question with a missing message or an invalid path is a configuration error.
 */
data class ZitadelUrlQuestion(val path: String?, val message: String?, val ttlSeconds: Long?)
