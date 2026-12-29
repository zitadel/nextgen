package com.zitadel.auth.dialect

import java.util.Locale

/**
 * Whether the caller of a request is a person ([USER]) or a service ([SERVICE]). A person signed in
 * through a login, and a service authenticated itself with its own key or a client credential. The
 * wire name is the lower-case name, which the other Zitadel auth libraries write in logs and
 * telemetry.
 */
enum class ZitadelPrincipalKind {
    USER,
    SERVICE;

    /** The lower-case name of the kind, as it is written on the wire: `user` or `service`. */
    fun wire(): String = name.lowercase(Locale.ROOT)
}
