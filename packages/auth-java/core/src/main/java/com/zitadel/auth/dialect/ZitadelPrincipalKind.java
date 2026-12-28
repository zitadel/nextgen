package com.zitadel.auth.dialect;

public enum ZitadelPrincipalKind {
    USER, SERVICE;

    public String wire() {
        return name().toLowerCase(java.util.Locale.ROOT);
    }
}
