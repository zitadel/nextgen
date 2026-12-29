package com.zitadel.auth.policy

/**
 * The resource of a COAZ question: its type and its ID, as written in the mapping. The ID is text,
 * so that a numeric ID is kept with every digit.
 */
data class ZitadelCoazResource(val type: String, val id: String)
