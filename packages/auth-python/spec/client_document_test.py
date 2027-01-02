import json

import fixture
import pytest

from zitadel_auth.client.registration import ZitadelClientDocument, ZitadelClientInfo
from zitadel_auth.failure.failure import ZitadelAuthError
from zitadel_auth.port.transport import Request

_INFO = ZitadelClientInfo(name="Orders", redirect_urls=["https://app.example.com/callback"])


def test_IsServedAtItsOwnAddress() -> None:
    address = "https://app.example.com/oauth/client.json"
    document = ZitadelClientDocument(url=address, info=_INFO)
    app = fixture.App()
    app.pages["/oauth/client.json"] = document.handler()
    status, _, body, _ = app.get("/oauth/client.json")
    assert status == 200 and json.loads(body)["client_id"] == address


@pytest.mark.parametrize(
    "address", ["http://app.example.com/client.json", "https://app.example.com"]
)
def test_CannotUseAsClientID(address: str) -> None:
    with pytest.raises(ZitadelAuthError, match="config_invalid"):
        ZitadelClientDocument(url=address, info=_INFO)


def test_ServesTheDocumentOnlyForReading() -> None:
    address = "https://app.example.com/client.json"
    document = ZitadelClientDocument(url=address, info=_INFO)
    assert document.handler()(Request(address, method="POST")).status >= 400
