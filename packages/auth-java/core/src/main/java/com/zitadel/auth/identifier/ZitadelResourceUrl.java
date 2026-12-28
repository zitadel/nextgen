package com.zitadel.auth.identifier;

import com.zitadel.auth.failure.ZitadelAuthException;

public record ZitadelResourceUrl(String value) {
    public ZitadelResourceUrl {
        if (!com.zitadel.auth.internal.Urls.isSecure(value)
                || com.zitadel.auth.internal.Urls.parse(value).getRawUserInfo() != null
                || !value.equals(value.strip()) || value.contains("#") || value.contains("?")) {
            throw ZitadelAuthException.config("resourceUrl");
        }
        value = value.replaceFirst("(?i)^(https://[^/?#]*):443(?=[/?#]|$)", "$1").replaceFirst("(?i)^(http://[^/?#]*):80(?=[/?#]|$)", "$1");
    }

    public static ZitadelResourceUrl of(String value) {
        return new ZitadelResourceUrl(value);
    }

    @Override
    public String toString() {
        return value;
    }
}
