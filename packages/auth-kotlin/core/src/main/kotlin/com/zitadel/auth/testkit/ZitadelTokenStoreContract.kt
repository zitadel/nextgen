package com.zitadel.auth.testkit

import com.zitadel.auth.client.ZitadelTokenStore
import com.zitadel.auth.testkit.Checks.check
import com.zitadel.auth.testkit.Checks.unique
import java.util.stream.IntStream

/**
 * The contract of a token store of the MCP client: every store passes it. A value is kept, given
 * out once when taken in parallel, gone after it is taken, and gone after its lifetime. A broken
 * store fails with an [AssertionError].
 */
object ZitadelTokenStoreContract {
    /**
     * Runs the checks against the store. It sleeps for about a second, because a value must expire
     * in the real time of the store.
     */
    fun verify(store: ZitadelTokenStore) {
        val key = unique("value")
        check(store.get(key) == null, "a missing key")
        store.put(key, "v", 60)
        check("v" == store.get(key), "the value is lost")
        check(
            IntStream.range(0, 100).parallel().filter { store.take(key) != null }.count() == 1L,
            "a value is taken twice",
        )
        check(store.get(key) == null, "a taken value stays")
        store.put(key, "v", 1)
        Thread.sleep(1100)
        check(store.get(key) == null, "the value does not expire")
    }
}
