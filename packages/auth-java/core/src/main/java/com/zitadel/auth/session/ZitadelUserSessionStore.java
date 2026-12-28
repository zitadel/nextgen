package com.zitadel.auth.session;

import com.zitadel.auth.identifier.ZitadelSessionId;

public interface ZitadelUserSessionStore {
    void create(ZitadelUserSessionRecord record);

    /** The record, or null. */
    ZitadelUserSessionRecord read(ZitadelSessionId id);

    boolean updateIfPresent(ZitadelUserSessionRecord record);

    void delete(ZitadelSessionId id);
}
