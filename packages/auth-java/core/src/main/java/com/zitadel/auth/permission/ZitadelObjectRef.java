package com.zitadel.auth.permission;

import com.zitadel.auth.failure.ZitadelAuthException;

public record ZitadelObjectRef(String type, String id) {
    public ZitadelObjectRef {
        if (type == null || type.isEmpty() || id == null || id.isEmpty()) {
            throw ZitadelAuthException.config("object");
        }
    }
}
