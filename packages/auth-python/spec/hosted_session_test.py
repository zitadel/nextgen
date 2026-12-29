import json

from zitadel_auth.credential.token import ZitadelSecret
from zitadel_auth.port.transport import Headers, Request, Response
from zitadel_auth.session.sources import ZitadelHostedSession


def _load(project: str) -> object:
    """A small server stands for the session server, which the mock does not have."""

    def transport(request: Request, timeout: float) -> Response:
        body = {"session_id": "s1", "project_id": project, "user_id": "ada"}
        return Response(
            200, Headers({"content-type": "application/json"}), json.dumps(body).encode()
        )

    hosted = ZitadelHostedSession(
        project_id="p1",
        project_secret=ZitadelSecret("0123456789abcdef0123456789abcdef"),
        transport=transport,
    ).for_server("http://127.0.0.1:9", True)
    headers = Headers({"cookie": "zitadel_session_p1=token"})
    return hosted.load(Request("http://127.0.0.1/", "GET", headers))


def test_ASessionThatTheServerHoldsIsRead() -> None:
    assert _load("p1").user_id == "ada"  # type: ignore[attr-defined]


def test_ASessionOfAnotherProjectIsRefused() -> None:
    assert _load("p2") is None
