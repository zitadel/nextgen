import pytest
import vectors

from zitadel_auth.credential.credential import ZitadelPublicCredential
from zitadel_auth.credential.sealer import ZitadelSealer
from zitadel_auth.credential.token import (
    ZitadelAccessToken,
    ZitadelRefreshToken,
    ZitadelSecret,
)
from zitadel_auth.failure.failure import ZitadelAuthError
from zitadel_auth.grant.grant import ZitadelTokenClient, ZitadelTokenRenewer, ZitadelTokenSet
from zitadel_auth.metadata.metadata import parse_server_metadata
from zitadel_auth.port.port import create_services
from zitadel_auth.port.web import Request, Response

_FILE = vectors.load("refresh")
_ISSUER = "https://zitadel.example.com"


@pytest.mark.parametrize("case", _FILE["cases"], ids=lambda c: c["name"])
def test_RefreshVectors(case: dict) -> None:
    def transport(request: Request, timeout: float) -> Response:
        body = case["body"]
        if isinstance(body, str):
            return Response(case["status"], body=body.encode())
        return vectors.json_response(body, case["status"])

    metadata = parse_server_metadata(
        {
            "issuer": _ISSUER,
            "authorization_endpoint": f"{_ISSUER}/authorize",
            "token_endpoint": f"{_ISSUER}/token",
            "jwks_uri": f"{_ISSUER}/keys",
        },
        _ISSUER,
    )
    services = create_services(transport=transport)
    client = ZitadelTokenClient(
        metadata=lambda: metadata,
        credential=ZitadelPublicCredential("app"),
        services=services,
        client_id="app",
    )
    try:
        ZitadelTokenRenewer(client, ZitadelSealer([ZitadelSecret("s" * 32)]), services).renew(
            ZitadelTokenSet(
                access_token=ZitadelAccessToken("access-1"),
                expires_at=None,
                refresh_token=ZitadelRefreshToken("refresh-1"),
            )
        )
        error = None
    except ZitadelAuthError as refused:
        error = str(refused.code)
    assert error == case["error"]
