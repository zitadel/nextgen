package com.zitadel.auth.login;

public enum ZitadelPrompt {
    NONE("none"), LOGIN("login"), CONSENT("consent"), SELECT_ACCOUNT("select_account"), CREATE("create");

    private final String wire;

    ZitadelPrompt(String wire) {
        this.wire = wire;
    }

    public String wire() {
        return wire;
    }
}
