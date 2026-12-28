import pytest

from zitadel_auth.client.store import ZitadelMemoryTokenStore
from zitadel_auth.client.testkit import token_store_contract


@pytest.mark.parametrize(
    "case", token_store_contract(ZitadelMemoryTokenStore), ids=lambda c: c.name
)
def test_MemoryTokenStore(case) -> None:
    case.run()
