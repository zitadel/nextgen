package com.zitadel.auth.session;

import java.util.Map;

/** Reads about the signed-in user of the hosted mode. The answers are parsed JSON. */
public final class ZitadelMe {
    /** One read. */
    @FunctionalInterface
    interface Reader {
        Object read(String path, boolean inProject, Map<String, String> query);
    }

    private final Reader reader;

    ZitadelMe(Reader reader) {
        this.reader = reader;
    }

    public Object profile(Map<String, String> query) { return reader.read("users/me", true, query); }
    public Object userSchema(Map<String, String> query) { return reader.read("users/me/schema", true, query); }
    public Object sessionDetails(Map<String, String> query) { return reader.read("sessions/me", true, query); }
    public Object sessions(Map<String, String> query) { return reader.read("users/me/sessions", true, query); }
    public Object passkeys(Map<String, String> query) { return reader.read("users/me/passkeys", true, query); }
    public Object identityLinks(Map<String, String> query) { return reader.read("users/me/identity_links", true, query); }
    public Object consents(Map<String, String> query) { return reader.read("users/me/consents", true, query); }
    public Object passwordState(Map<String, String> query) { return reader.read("users/me/password", true, query); }
    public Object accessTokens(Map<String, String> query) {
        return reader.read("users/me/personal_access_tokens", false, query);
    }
    public Object teams(Map<String, String> query) { return reader.read("users/me/teams", true, query); }
}
