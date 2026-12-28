from urllib.parse import urlencode

import pytest
import vectors

from zitadel_auth.auth import ZitadelAuth
from zitadel_auth.config.config import ZitadelAuthConfig, ZitadelLifetime
from zitadel_auth.credential.sealer import ZitadelSealer
from zitadel_auth.credential.token import ZitadelSecret
from zitadel_auth.options import ZitadelAuthOptions
from zitadel_auth.port.web import Headers, Request, Response
from zitadel_auth.session.sources import ZitadelMemoryStore, ZitadelStoredSession

_FILE = vectors.load("logout")


@pytest.mark.parametrize("case", _FILE["cases"], ids=lambda c: c["name"])
def test_LogoutVectors(case: dict) -> None:
    clock = vectors.Clock(_FILE["now"])
    issuer = _FILE["issuer"]
    metadata = {
        "issuer": issuer,
        "authorization_endpoint": f"{issuer}/authorize",
        "token_endpoint": f"{issuer}/token",
        "jwks_uri": f"{issuer}/keys",
    }

    def transport(request: Request, timeout: float) -> Response:
        return vectors.json_response(_FILE["jwks"] if request.url.endswith("/keys") else metadata)

    secret = ZitadelSecret("s" * 32)
    lifetime = ZitadelLifetime(3600, 3600)
    auth = ZitadelAuth(
        ZitadelAuthConfig(
            issuer=issuer,
            client_id=_FILE["clientId"],
            redirect_url="https://app.example.com/auth/callback",
            secrets=(secret,),
            lifetime=lifetime,
        ),
        ZitadelAuthOptions(
            clock=clock,
            transport=transport,
            session_source=ZitadelStoredSession(
                store=ZitadelMemoryStore(),
                sealer=ZitadelSealer([secret]),
                lifetime=lifetime,
                clock=clock,
            ),
        ),
    )
    response = auth.logout.back_channel().receive(
        Request(
            "https://app.example.com/auth/backchannel-logout",
            "POST",
            Headers({"content-type": "application/x-www-form-urlencoded"}),
            urlencode({"logout_token": case["token"]}).encode(),
        )
    )
    assert (response.status == 200) == case["accepted"]
