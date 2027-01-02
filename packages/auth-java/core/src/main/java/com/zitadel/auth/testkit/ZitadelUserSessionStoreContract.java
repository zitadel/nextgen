package com.zitadel.auth.testkit;

import com.zitadel.auth.identifier.ZitadelSessionId;
import com.zitadel.auth.identifier.ZitadelUserId;
import com.zitadel.auth.session.ZitadelUserSessionRecord;
import com.zitadel.auth.session.ZitadelUserSessionStore;
import java.time.Instant;
import static com.zitadel.auth.testkit.Checks.*;

/** Every session store passes this. */
public final class ZitadelUserSessionStoreContract {
    private ZitadelUserSessionStoreContract() {
    }

    public static void verify(ZitadelUserSessionStore store) {
        ZitadelSessionId id = ZitadelSessionId.of(unique("session"));
        ZitadelUserSessionRecord record = new ZitadelUserSessionRecord(id, ZitadelUserId.of("user-1"), null, "data",
                Instant.now().plusSeconds(60));
        check(store.read(id) == null, "a missing record");
        check(!store.updateIfPresent(record), "an update makes a record");
        check(store.read(id) == null, "an update makes a record");
        store.create(record);
        check(store.read(id) != null && "data".equals(store.read(id).data()), "the record is lost");
        check(store.updateIfPresent(record), "an update is refused");
        store.delete(id);
        check(store.read(id) == null, "the record stays");
        check(!store.updateIfPresent(record), "a deleted record comes back");
    }
}
