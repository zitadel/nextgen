package com.zitadel.auth.permission;

/** {@code reason} may be null. */
public record ZitadelAnswer(boolean allowed, String reason) {
    public static ZitadelAnswer allow() {
        return new ZitadelAnswer(true, null);
    }

    public static ZitadelAnswer deny(String reason) {
        return new ZitadelAnswer(false, reason);
    }
}
