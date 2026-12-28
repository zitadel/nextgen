package com.zitadel.auth.testkit;

import com.zitadel.auth.client.ZitadelTokenStore;
import java.util.stream.IntStream;
import static com.zitadel.auth.testkit.Checks.*;

/** Every token store of the MCP client passes this. */
public final class ZitadelTokenStoreContract {
    private ZitadelTokenStoreContract() {
    }

    public static void verify(ZitadelTokenStore store) throws InterruptedException {
        String key = unique("value");
        check(store.get(key) == null, "a missing key");
        store.put(key, "v", 60);
        check("v".equals(store.get(key)), "the value is lost");
        check(IntStream.range(0, 100).parallel().filter(i -> store.take(key) != null).count() == 1,
                "a value is taken twice");
        check(store.get(key) == null, "a taken value stays");
        store.put(key, "v", 1);
        Thread.sleep(1100);
        check(store.get(key) == null, "the value does not expire");
    }
}
