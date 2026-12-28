import json
from urllib.parse import urlsplit

import pytest
import vectors
from helpers import OWN, Zitadel, browser, hosted

from zitadel_auth.credential.token import ZitadelSecret
from zitadel_auth.failure.failure import ZitadelAuthError
from zitadel_auth.port.web import Headers, Request, Response
from zitadel_auth.session.me import ZitadelMe
from zitadel_auth.session.sources import ZitadelHostedSession
from zitadel_auth.testkit.fakes import fake_user

_READS = vectors.load("hosted")["meReads"]
_NAMES = {
    "profile": "profile",
    "userSchema": "user_schema",
    "sessionDetails": "session_details",
    "sessions": "sessions",
    "passkeys": "passkeys",
    "identityLinks": "identity_links",
    "consents": "consents",
    "passwordState": "password_state",
    "accessTokens": "access_tokens",
    "teams": "teams",
}


@pytest.mark.parametrize("name", list(_READS))
def test_MeReadVectors(name: str) -> None:
    calls = []

    def transport(request: Request, timeout: float) -> Response:
        url = urlsplit(request.url)
        query = f"?{url.query}" if url.query else ""
        cookie = request.headers.get("cookie")
        calls.append(f"{request.method} {url.path}{query} {cookie}")
        body = {"session_id": "s", "project_id": "abc", "user_id": "ada"}
        return Response(200, Headers(), json.dumps(body).encode())

    hosted = ZitadelHostedSession(
        project_id="abc", project_secret=ZitadelSecret("x"), transport=transport
    ).for_server("https://zitadel.example.com", False)
    session = fake_user()
    me = hosted.me(session)
    assert me is not None
    assert getattr(me, _NAMES[name])()["user_id"] == "ada"
    token = session.tokens.access_token.reveal()
    assert calls == [f"GET {_READS[name]} __Host-zitadel_session={token}"]


def _me(zitadel: Zitadel) -> ZitadelMe:
    source = hosted(zitadel)
    session = source.load(browser([f"{OWN}=tok"]))
    zitadel.calls.clear()
    me = source.me(session)
    assert me is not None
    return me


def test_MeSendsTheQueryAndTheNamedProject() -> None:
    zitadel = Zitadel()
    _me(zitadel).sessions({"limit": "2", "project_id": "other"})
    assert zitadel.calls == ["GET /api/v1/projects/other/users/me/sessions?limit=2"]


@pytest.mark.parametrize(("status", "code"), [(401, "server_refused"), (502, "server_unavailable")])
def test_MeFailsWhenTheServerRefuses(status: int, code: str) -> None:
    zitadel = Zitadel()
    me = _me(zitadel)
    zitadel.status = status
    with pytest.raises(ZitadelAuthError, match=code):
        me.profile()


def test_MeNeedsASession() -> None:
    assert hosted(Zitadel()).me(None) is None
