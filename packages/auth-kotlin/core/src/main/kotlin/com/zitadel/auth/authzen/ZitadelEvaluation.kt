package com.zitadel.auth.authzen

/**
 * One AuthZEN question: may the subject do the action to the resource, with this context. The
 * context may be null, which means that there is none.
 */
data class ZitadelEvaluation(
    val subject: ZitadelEntity,
    val action: String,
    val resource: ZitadelEntity,
    val context: Map<String, Any?>?,
)
