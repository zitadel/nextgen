package com.zitadel.auth.testkit;

import com.zitadel.auth.port.ZitadelCache;
import java.util.stream.IntStream;
import static com.zitadel.auth.testkit.Checks.*;

/** Every cache passes this. */
public final class ZitadelCacheContract {
    private ZitadelCacheContract() {
    }

    public static void verify(ZitadelCache cache) throws InterruptedException {
        check(cache.get(unique("missing")) == null, "a missing key");
        String key = unique("value");
        cache.put(key, "v", 1);
        check("v".equals(cache.get(key)), "the value is lost");
        Thread.sleep(1100);
        check(cache.get(key) == null, "the value does not expire");
        String add = unique("add");
        check(IntStream.range(0, 1000).parallel().filter(i -> cache.addIfAbsent(add, 60)).count() == 1,
                "not exactly one add won");
    }
}
