package com.zitadel.auth.session;

import com.zitadel.auth.identifier.ZitadelServerSessionId;
import com.zitadel.auth.identifier.ZitadelSessionId;
import com.zitadel.auth.identifier.ZitadelUserId;
import java.util.Map;
import java.util.concurrent.ConcurrentHashMap;

/** Sessions in memory, for one process. */
public final class ZitadelMemoryStore implements ZitadelUserSessionStore, ZitadelSessionIndex {
    private final Map<ZitadelSessionId, ZitadelUserSessionRecord> records = new ConcurrentHashMap<>();

    @Override
    public void create(ZitadelUserSessionRecord record) {
        records.put(record.id(), record);
    }

    @Override
    public ZitadelUserSessionRecord read(ZitadelSessionId id) {
        return records.get(id);
    }

    @Override
    public boolean updateIfPresent(ZitadelUserSessionRecord record) {
        return records.replace(record.id(), record) != null;
    }

    @Override
    public void delete(ZitadelSessionId id) {
        records.remove(id);
    }

    @Override
    public void deleteByUser(ZitadelUserId id) {
        records.values().removeIf(r -> r.userId().equals(id));
    }

    @Override
    public void deleteByServerSession(ZitadelServerSessionId id) {
        records.values().removeIf(r -> id.equals(r.serverSessionId()));
    }
}
