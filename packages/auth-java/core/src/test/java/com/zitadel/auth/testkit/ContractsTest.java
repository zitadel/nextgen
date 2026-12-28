package com.zitadel.auth.testkit;

import com.zitadel.auth.client.ZitadelMemoryTokenStore;
import com.zitadel.auth.port.ZitadelMemoryCache;
import com.zitadel.auth.port.ZitadelMemoryLocker;
import com.zitadel.auth.session.ZitadelMemoryStore;
import org.junit.jupiter.api.Test;

class ContractsTest {
    @Test
    void theOwnPartsPass() throws InterruptedException {
        ZitadelCacheContract.verify(new ZitadelMemoryCache());
        ZitadelLockerContract.verify(new ZitadelMemoryLocker());
        ZitadelTokenStoreContract.verify(new ZitadelMemoryTokenStore());
        ZitadelUserSessionStoreContract.verify(new ZitadelMemoryStore());
    }
}
