package com.zitadel.auth.testkit;

import com.zitadel.auth.port.ZitadelAddOutcome;
import com.zitadel.auth.port.ZitadelCache;
import com.zitadel.auth.port.ZitadelQuota;
import java.util.List;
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
        limits(cache);
        expiry(cache);
    }

    private static void limits(ZitadelCache cache) {
        ZitadelQuota many = new ZitadelQuota(unique("owner"), 10);
        List<ZitadelAddOutcome> outcomes = IntStream.range(0, 100).parallel()
                .mapToObj(i -> cache.addWithinLimit(unique("key"), 60, many)).toList();
        check(outcomes.stream().filter(one -> one == ZitadelAddOutcome.ADDED).count() == 10, "not exactly the limit");
        check(outcomes.stream().filter(one -> one == ZitadelAddOutcome.OVER_LIMIT).count() == 90,
                "not over the limit");
        String key = unique("key");
        ZitadelQuota one = new ZitadelQuota(unique("owner"), 1);
        check(cache.addWithinLimit(key, 60, one) == ZitadelAddOutcome.ADDED, "not added");
        check(cache.addWithinLimit(key, 60, one) == ZitadelAddOutcome.PRESENT, "a repeat is not found");
        check(cache.addWithinLimit(unique("key"), 60, one) == ZitadelAddOutcome.OVER_LIMIT, "the limit does not hold");
        check(cache.addWithinLimit(key, 60, one) == ZitadelAddOutcome.PRESENT, "a used key was removed");
        ZitadelQuota other = new ZitadelQuota(unique("owner"), 1);
        check(cache.addWithinLimit(unique("key"), 60, other) == ZitadelAddOutcome.ADDED, "another owner is refused");
    }

    private static void expiry(ZitadelCache cache) throws InterruptedException {
        ZitadelQuota quota = new ZitadelQuota(unique("owner"), 1);
        cache.addWithinLimit(unique("key"), 1, quota);
        Thread.sleep(1100);
        check(cache.addWithinLimit(unique("key"), 1, quota) == ZitadelAddOutcome.ADDED, "no room");
    }
}
