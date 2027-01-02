"""What every ``ZitadelTokenStore`` must do."""

from __future__ import annotations

import time
import uuid
from collections.abc import Callable
from concurrent.futures import ThreadPoolExecutor

from zitadel_auth.client.store import ZitadelTokenStore
from zitadel_auth.testkit.contracts import ZitadelContractCase, expect_equal


def token_store_contract(
    create: Callable[[], ZitadelTokenStore],
) -> list[ZitadelContractCase]:
    def key() -> str:
        return f"zitadel:mcp:contract:{uuid.uuid4()}"

    def gives() -> None:
        store, one = create(), key()
        store.put(one, "a", 60)
        store.put(one, "b", 60)
        expect_equal(store.get(one), "b", "get")
        expect_equal(store.get(key()), None, "get of an unknown key")

    def takes_once() -> None:
        store, one = create(), key()
        store.put(one, "a", 60)
        with ThreadPoolExecutor(32) as pool:
            taken = list(pool.map(lambda _: store.take(one), range(1000)))
        expect_equal(len([v for v in taken if v is not None]), 1, "successful takes")
        expect_equal(store.get(one), None, "get after take")

    def forgets() -> None:
        store, one = create(), key()
        store.put(one, "a", 1)
        time.sleep(1.1)
        expect_equal(store.get(one), None, "get after the life")

    return [
        ZitadelContractCase("gives the value that was put, and nothing for another key", gives),
        ZitadelContractCase("takes a value once, also for 1,000 parallel takes", takes_once),
        ZitadelContractCase("forgets a value after its life", forgets),
    ]
