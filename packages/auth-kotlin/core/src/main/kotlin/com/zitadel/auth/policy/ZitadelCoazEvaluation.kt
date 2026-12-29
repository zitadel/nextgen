package com.zitadel.auth.policy

import com.zitadel.auth.internal.Json

/**
 * One question of a COAZ mapping: the action, the resource and the context. The context may be
 * null. The subject is added by the rule, so that every question of a mapping asks about the
 * caller.
 */
data class ZitadelCoazEvaluation(
    val action: String,
    val resource: ZitadelCoazResource,
    val context: Map<String, Any?>?,
) {
    internal fun toMap(): Map<String, Any> =
        Json.of(
            "action",
            mapOf("name" to action),
            "resource",
            mapOf("type" to resource.type, "id" to resource.id),
            "context",
            context,
        )
}
