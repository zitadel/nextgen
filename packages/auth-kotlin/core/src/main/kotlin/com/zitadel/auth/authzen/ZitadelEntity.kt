package com.zitadel.auth.authzen

/**
 * An AuthZEN entity: a type and an ID, such as `identity` and a user ID, or `tool` and a tool name.
 * The ID is written as it is given, unless the decision point asks for another encoding.
 */
data class ZitadelEntity(val type: String, val id: String)
