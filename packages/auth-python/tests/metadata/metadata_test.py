import pytest
from helpers import answer, code_of

from zitadel_auth.failure.failure import ZitadelAuthError
from zitadel_auth.metadata.metadata import ZitadelDiscovery, parse_server_metadata
from zitadel_auth.port.port import create_services
from zitadel_auth.port.web import Request, Response

_FILE = {
    "cases": [
        {
            "name": "v4",
            "issuer": "https://zitadel.example.com",
            "document": {
                "issuer": "https://zitadel.example.com",
                "authorization_endpoint": "https://zitadel.example.com/oauth/v2/authorize",
                "token_endpoint": "https://zitadel.example.com/oauth/v2/token",
                "jwks_uri": "https://zitadel.example.com/oauth/v2/keys",
                "introspection_endpoint": "https://zitadel.example.com/oauth/v2/introspect",
                "end_session_endpoint": "https://zitadel.example.com/oidc/v1/end_session",
            },
            "error": None,
        },
        {
            "name": "v5",
            "issuer": "https://zitadel.example.com/project",
            "document": {
                "issuer": "https://zitadel.example.com/project",
                "authorization_endpoint": "https://zitadel.example.com/project/oauth/v2/authorize",
                "token_endpoint": "https://zitadel.example.com/project/oauth/v2/token",
                "jwks_uri": "https://zitadel.example.com/project/oauth/v2/keys",
                "authorization_response_iss_parameter_supported": True,
                "client_id_metadata_document_supported": True,
                "code_challenge_methods_supported": ["S256"],
            },
            "error": None,
        },
        {
            "name": "loopback",
            "issuer": "http://localhost:8080",
            "document": {
                "issuer": "http://localhost:8080",
                "authorization_endpoint": "http://localhost:8080/oauth/v2/authorize",
                "token_endpoint": "http://localhost:8080/oauth/v2/token",
                "jwks_uri": "http://localhost:8080/oauth/v2/keys",
            },
            "error": None,
        },
        {
            "name": "other issuer",
            "issuer": "https://zitadel.example.com",
            "document": {
                "issuer": "https://zitadel.example.com/",
                "authorization_endpoint": "https://zitadel.example.com//oauth/v2/authorize",
                "token_endpoint": "https://zitadel.example.com//oauth/v2/token",
                "jwks_uri": "https://zitadel.example.com//oauth/v2/keys",
            },
            "error": "issuer_mismatch",
        },
        {
            "name": "plain endpoint",
            "issuer": "https://zitadel.example.com",
            "document": {
                "issuer": "https://zitadel.example.com",
                "authorization_endpoint": "https://zitadel.example.com/oauth/v2/authorize",
                "token_endpoint": "http://zitadel.example.com/token",
                "jwks_uri": "https://zitadel.example.com/oauth/v2/keys",
            },
            "error": "server_refused",
        },
        {
            "name": "not an object",
            "issuer": "https://zitadel.example.com",
            "document": [1],
            "error": "server_refused",
        },
    ]
}


@pytest.mark.parametrize("case", _FILE["cases"], ids=lambda c: c["name"])
def test_MetadataVectors(case: dict) -> None:
    try:
        parse_server_metadata(case["document"], case["issuer"])
        error = None
    except ZitadelAuthError as refused:
        error = str(refused.code)
    assert error == case["error"]


_ISSUER = "https://id.example.com"
_DOCUMENT = {"issuer": _ISSUER, "token_endpoint": f"{_ISSUER}/token"}


def _discovery(reply):  # type: ignore[no-untyped-def]
    calls: list[str] = []

    def transport(request: Request, timeout: float) -> Response:
        calls.append(request.url)
        return reply(request)

    return ZitadelDiscovery(create_services(transport=transport)), calls


def test_DiscoverCachesAndFallsBack() -> None:
    discovery, calls = _discovery(
        lambda r: answer(_DOCUMENT) if "oauth-authorization" in r.url else Response(404)
    )
    assert discovery.discover(_ISSUER).token_endpoint == f"{_ISSUER}/token"
    discovery.discover(_ISSUER)
    assert len(calls) == 2


def test_AServerThatIsDownIsNotARefusal() -> None:
    discovery, _ = _discovery(lambda r: Response(500 if "openid" in r.url else 404))
    assert code_of(lambda: discovery.discover(_ISSUER)) == "server_unavailable"
    discovery, _ = _discovery(lambda r: Response(404))
    assert code_of(lambda: discovery.discover(_ISSUER)) == "server_refused"


def test_ParseRefusals() -> None:
    for document in (None, [], {"issuer": "https://other"}, {"issuer": _ISSUER}):
        assert code_of(lambda d=document: parse_server_metadata(d, _ISSUER)) is not None


def test_DocumentRoundTrip() -> None:
    found = parse_server_metadata(
        {**_DOCUMENT, "jwks_uri": "http://plain.example/keys", "end_session_endpoint": _ISSUER},
        _ISSUER,
    )
    assert found.keys_url is None and found.end_session_endpoint == _ISSUER
