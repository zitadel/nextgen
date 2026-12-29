import json

import pytest

from zitadel_auth.client.registration import ZitadelClientDocument, ZitadelClientInfo
from zitadel_auth.failure.failure import ZitadelAuthError
from zitadel_auth.metadata.metadata import ZitadelServerMetadata
from zitadel_auth.port.transport import Request
from zitadel_auth.testkit.issuer import fake_signer

_URL = "https://a.example.com/oauth/client.json"


def test_ServesItselfWithALifetime() -> None:
    info = ZitadelClientInfo(name="Agent", redirect_urls=["https://a.example.com/cb"])
    url = "https://a.example.com/oauth/client.json"
    handle = ZitadelClientDocument(url=url, info=info, cache_for_seconds=60).handler()
    answer = handle(Request(url))
    assert answer.status == 200
    assert answer.headers.get("cache-control") == "public, max-age=60"
    body = json.loads(answer.body)
    assert body["client_id"] == url
    assert body["application_type"] == "web"
    assert body["token_endpoint_auth_method"] == "none"
    assert handle(Request(url, method="POST")).status == 405
    assert handle(Request("https://a.example.com/oauth/other")).status == 404


@pytest.mark.parametrize(
    "address",
    [
        "https://a.example.com",
        "http://a.example.com/c.json",
        "https://a.example.com/../c",
        "https://u@a.example.com/c.json",
        "https://a.example.com/c.json#x",
    ],
)
def test_RefusesAnAddressThatIsNotAClientDocumentURL(address: str) -> None:
    info = ZitadelClientInfo(name="Agent", redirect_urls=["https://a.example.com/cb"])
    with pytest.raises(ZitadelAuthError) as raised:
        ZitadelClientDocument(url=address, info=info)
    assert raised.value.setting == "clientDocument"


def test_ClientDocumentRefusesAFragment() -> None:
    info = ZitadelClientInfo(name="Agent", redirect_urls=["https://a.example.com/cb"])
    with pytest.raises(ZitadelAuthError) as raised:
        ZitadelClientDocument(url=f"{_URL}#x", info=info)
    assert raised.value.setting == "clientDocument"


@pytest.mark.parametrize(
    ("redirect", "application_type"),
    [("http://127.0.0.1/cb", "native"), ("https://a.example.com/cb", "web")],
)
def test_SaysNativeForLocalRedirectAddressesOnly(redirect: str, application_type: str) -> None:
    info = ZitadelClientInfo(name="Agent", redirect_urls=[redirect])
    document = ZitadelClientDocument(url=_URL, info=info)
    assert document.to_dict()["application_type"] == application_type


def test_ListsThePublicKeyOfASigner() -> None:
    info = ZitadelClientInfo(name="Agent", redirect_urls=["https://a.example.com/cb"])
    signer = fake_signer()
    fields = ZitadelClientDocument(url=_URL, info=info, signer=signer).to_dict()
    key = signer.public_key()
    assert fields["token_endpoint_auth_method"] == "private_key_jwt"
    assert fields["jwks"]["keys"][0]["use"] == "sig"
    assert fields["jwks"]["keys"][0]["alg"] == key.algorithm


def test_AppliesWhereTheServerReadsDocuments() -> None:
    info = ZitadelClientInfo(name="Agent", redirect_urls=["https://a.example.com/cb"])
    document = ZitadelClientDocument(url=_URL, info=info)
    issuer = "https://id.example.com"
    token_endpoint = "https://id.example.com/token"
    unsupported = ZitadelServerMetadata(issuer=issuer, token_endpoint=token_endpoint)
    supported = ZitadelServerMetadata(
        issuer=issuer, token_endpoint=token_endpoint, client_id_metadata_document_supported=True
    )
    assert document.client(unsupported) is None
    registered = document.client(supported)
    assert registered is not None and registered.client_id == _URL
