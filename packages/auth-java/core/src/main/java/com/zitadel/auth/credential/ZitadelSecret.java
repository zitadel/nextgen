package com.zitadel.auth.credential;

import com.zitadel.auth.failure.ZitadelAuthException;

/** A secret value. It never prints. */
public class ZitadelSecret {
    private final String value;

    protected ZitadelSecret(String value) {
        if (value == null || value.isEmpty()) {
            throw ZitadelAuthException.config("secret");
        }
        this.value = value;
    }

    public static ZitadelSecret of(String value) {
        return new ZitadelSecret(value);
    }

    public String reveal() {
        return value;
    }

    @Override
    public final String toString() {
        return "[redacted]";
    }

    @Override
    public final boolean equals(Object other) {
        return other != null && other.getClass() == getClass()
                && com.zitadel.auth.internal.Bytes.constantTimeEquals(((ZitadelSecret) other).value, value);
    }

    @Override
    public final int hashCode() {
        return value.hashCode();
    }
}
