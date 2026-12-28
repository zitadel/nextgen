import pytest
import vectors

from zitadel_auth.config.config import ZitadelLifetime
from zitadel_auth.credential.sealer import ZitadelSealer
from zitadel_auth.credential.token import ZitadelAccessToken, ZitadelSecret
from zitadel_auth.failure.failure import ZitadelAuthError
from zitadel_auth.grant.grant import ZitadelTokenSet
from zitadel_auth.internal.text import parse_json
from zitadel_auth.port.web import Headers, Request, Response
from zitadel_auth.session.session import ZitadelUserSession, decode_session, encode_session
from zitadel_auth.session.sources import ZitadelCookieSession, ZitadelHostedSession

_COOKIE = vectors.load("cookie")
_HOSTED = vectors.load("hosted")
_RESOURCES = vectors.load("resources")


def _sealer(secret: str) -> ZitadelSealer:
    return ZitadelSealer([ZitadelSecret(secret)])


@pytest.mark.parametrize("case", _COOKIE["cases"])
def test_CookieVectors(case: dict) -> None:
    sealer = _sealer(_COOKIE["secret"])
    assert sealer.open(case["purpose"], case["sealed"]) == case["plaintext"]
    sealed = sealer.seal(case["purpose"], case["plaintext"])
    assert sealer.open(case["purpose"], sealed) == case["plaintext"]


def test_CookieVectorPayloadsAndChunks() -> None:
    sealer = _sealer(_COOKIE["secret"])
    for one in _COOKIE["payloads"]:
        plain = sealer.open(one["purpose"], one["sealed"])
        assert plain is not None
        assert parse_json(plain) == one["json"], one["purpose"]
    clock = vectors.Clock(_COOKIE["payloads"][0]["now"])
    source = ZitadelCookieSession(sealer=sealer, lifetime=ZitadelLifetime(3600, 3600), clock=clock)

    def user(size: int) -> ZitadelUserSession:
        return ZitadelUserSession(
            clock=clock,
            id="s1",
            user_id="ada",
            claims={"large": "x" * size},
            tokens=ZitadelTokenSet(access_token=ZitadelAccessToken("a"), expires_at=None),
            created_at=clock.now(),
            last_used=clock.now(),
        )

    cookies = source.save(user(2 * _COOKIE["chunkSize"]))
    assert len(cookies) >= 3
    name, value = cookies[0].split(";")[0].split("=", 1)
    assert name == "__Host-zitadel-session.1" and len(value) == _COOKIE["chunkSize"]
    with pytest.raises(ZitadelAuthError) as refused:
        source.save(user(_COOKIE["chunkSize"] * _COOKIE["maxChunks"]))
    assert refused.value.code == "session_too_large"


def test_ResourceVectorSession() -> None:
    sealer = _sealer(_RESOURCES["secret"])
    for one in _RESOURCES["payloads"]:
        plain = sealer.open(one["purpose"], one["sealed"])
        assert plain is not None
        assert parse_json(plain) == one["json"]
        if one["purpose"] == "session":
            session = decode_session(plain, vectors.Clock(one["now"]))
            assert session is not None
            assert parse_json(encode_session(session)) == {"claims": {}, **one["json"]}


def _hosted(status: int, body: object) -> ZitadelHostedSession:
    def transport(request: Request, timeout: float) -> Response:
        return vectors.json_response(body, status)

    source = ZitadelHostedSession(
        project_id="abc",
        project_secret=ZitadelSecret("secret"),
        transport=transport,
        clock=vectors.Clock(1_800_000_000),
    )
    return source.for_server("https://zitadel.example.com", False)


@pytest.mark.parametrize("case", _HOSTED["probe"], ids=lambda c: c["name"])
def test_ProbeVectors(case: dict) -> None:
    source = _hosted(case["status"], case["body"])
    own = "__Host-zitadel_session_abc"
    request = Request("https://app.example.com/", "GET", Headers({"cookie": f"{own}=tok"}))
    try:
        opened = source.probe(request)
    except ZitadelAuthError as error:
        assert error.code == "server_unavailable" and case["verdict"] == "undecided"
        return
    if opened.session is not None and opened.session.user_id == "ada":
        got = "live"
    elif opened.cookies and opened.cookies[0].startswith(f"{own}=; Path=/; Max-Age=0"):
        got = "refused"
    else:
        got = "anonymous"
    assert got == case["verdict"]


@pytest.mark.parametrize("case", _HOSTED["cookieNames"])
def test_CookieNameVectors(case: dict) -> None:
    source = ZitadelHostedSession(
        project_id=case["project"],
        project_secret=ZitadelSecret("secret"),
        transport=lambda request, timeout: Response(500),
    ).for_server("https://zitadel.example.com", not case["secure"])
    assert source.cookies() == (case["name"], case["shared"])
