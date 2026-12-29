import pytest

from zitadel_auth.client.registration import ZitadelClientDocument, ZitadelClientInfo
from zitadel_auth.failure.failure import ZitadelAuthError
from zitadel_auth.port.transport import Request


def test_ClientDocument() -> None:
    info = ZitadelClientInfo(name="Agent", redirect_urls=["https://a.example.com/cb"])
    for bad in (
        "http://a.example.com/c.json",
        "https://a.example.com",
        "https://a.example.com/../c",
        "https://u@a.example.com/c",
    ):
        with pytest.raises(ZitadelAuthError):
            ZitadelClientDocument(url=bad, info=info)
    url = "https://a.example.com/oauth/client.json"
    document = ZitadelClientDocument(url=url, info=info, cache_for_seconds=60)
    answer = document.handler()(Request(url))
    assert answer.status == 200
    assert answer.headers.get("cache-control") == "public, max-age=60"
