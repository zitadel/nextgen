package com.zitadel.auth.permission

import com.zitadel.auth.failure.ZitadelAuthException

/**
 * A reference to one object of the application, by its type and its ID, such as a document with the
 * ID 42. Neither part may be empty, and an empty part is refused with a configuration error for the
 * field `object`.
 */
data class ZitadelObjectRef(val type: String, val id: String) {
    init {
        if (type.isEmpty() || id.isEmpty()) {
            throw ZitadelAuthException.config("object")
        }
    }
}
