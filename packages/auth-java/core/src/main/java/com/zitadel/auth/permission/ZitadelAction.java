package com.zitadel.auth.permission;

import com.zitadel.auth.failure.ZitadelAuthException;

public record ZitadelAction(String value) implements ZitadelSubject {
    public ZitadelAction {
        if (value == null || value.isEmpty()) {
            throw ZitadelAuthException.config("action");
        }
    }

    public static ZitadelAction of(String value) {
        return new ZitadelAction(value);
    }

    @Override
    public String kind() {
        return "action";
    }
}
