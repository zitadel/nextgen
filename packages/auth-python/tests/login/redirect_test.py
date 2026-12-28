from urllib.parse import parse_qs, parse_qsl, urlsplit

import pytest
import vectors

from zitadel_auth.config.config import ZitadelSignInOptions
from zitadel_auth.credential.sealer import ZitadelSealer
from zitadel_auth.credential.token import ZitadelSecret
from zitadel_auth.internal.text import parse_json
from zitadel_auth.login.redirect import (
    ZitadelAttemptCookie,
    ZitadelLoginAttempt,
    ZitadelReturnTo,
    login_page_url,
    pending_sign_in,
)
from zitadel_auth.port.web import Headers, Request

_RETURN = vectors.load("return_to")
_HOSTED = vectors.load("hosted")


def _options(values: dict) -> ZitadelSignInOptions:
    return ZitadelSignInOptions(
        account_name=values.get("accountName", ""),
        flow_purpose=values.get("flowPurpose", ""),
        team_id=values.get("teamId", ""),
    )


def test_ReturnToVectors() -> None:
    origin = _RETURN["origin"]
    for one in _RETURN["safe"]:
        found = ZitadelReturnTo.resolve(one["value"], origin, "/fallback")
        assert urlsplit(found).path == one["path"]
    for value in _RETURN["refused"]:
        assert ZitadelReturnTo.resolve(value, origin, "/fallback") == "/fallback", value


@pytest.mark.parametrize("case", _HOSTED["loginRedirects"], ids=lambda c: c["name"])
def test_LoginPageVectors(case: dict) -> None:
    found = urlsplit(
        login_page_url(
            case["loginPath"],
            "https://app.example.com" + case["request"],
            _options(case["options"]),
        )
    )
    assert found.path == case["path"]
    assert dict(parse_qsl(found.query)) == case["query"]


def test_PendingSignInVectors() -> None:
    for query in _HOSTED["pendingSignIn"]["pending"]:
        assert pending_sign_in(parse_qs(query, keep_blank_values=True)), query
    for query in _HOSTED["pendingSignIn"]["none"]:
        assert not pending_sign_in(parse_qs(query, keep_blank_values=True)), query


def test_AttemptVectors() -> None:
    cookie = vectors.load("cookie")
    sealer = ZitadelSealer([ZitadelSecret(cookie["secret"])])
    for file in (cookie, vectors.load("resources")):
        for one in file["payloads"]:
            if one["purpose"] != "attempt":
                continue
            plain = sealer.open("attempt", one["sealed"])
            assert plain is not None
            wire = parse_json(plain)
            assert [ZitadelLoginAttempt.from_wire(a).to_wire() for a in wire] == one["json"]


@pytest.mark.parametrize(
    ("value", "want"),
    [
        ("/orders?x=1#y", "/orders?x=1#y"),
        ("https://app.example.com/a", "/a"),
        ("https://evil.example.com/a", None),
        ("http://app.example.com/a", None),
        ("//evil.example.com", None),
        ("/\\evil.example.com", None),
        ("/%2F%2Fevil", None),
        ("javascript:alert(1)", None),
        ("/a\n", None),
        (" /a", None),
        ("orders", None),
        ("", None),
        ("https://u@app.example.com/a", None),
        ("https://app.example.com//evil", None),
    ],
)
def test_ParseReturnTo(value: str, want: str | None) -> None:
    origin = "https://app.example.com/auth/callback"
    assert ZitadelReturnTo.resolve(value, origin, "/fallback") == (want or "/fallback")


def test_AttemptCookie() -> None:
    clock = vectors.Clock(1000)
    jar = ZitadelAttemptCookie(ZitadelSealer([ZitadelSecret("s" * 32)]), clock)
    attempts = [
        ZitadelLoginAttempt(state=letter, nonce="n", verifier="v", return_to="/", created_at=1000)
        for letter in "abcdefg"
    ]
    cookie = jar.write(attempts)
    assert cookie.startswith("__Host-zitadel") and "Secure" in cookie and "HttpOnly" in cookie
    sent = Request("https://app.example.com/", "GET", Headers({"cookie": cookie.split(";")[0]}))
    assert [one.state for one in jar.read(sent)] == list("cdefg")
    clock.time += 11 * 60
    assert jar.read(sent) == []
    assert "Max-Age=0" in jar.write([])


def test_ResourceVectorAttempt() -> None:
    resources = vectors.load("resources")
    sealer = ZitadelSealer([ZitadelSecret(resources["secret"])])
    one = next(p for p in resources["payloads"] if p["name"] == "login attempts")
    jar = ZitadelAttemptCookie(sealer, vectors.Clock(one["now"]), False)
    headers = Headers({"cookie": f"zitadel-attempt={one['sealed']}"})
    found = jar.read(Request("http://localhost/", "GET", headers))
    assert len(found) == 1 and len(found[0].resources or ()) == 2
    assert (found[0].projects or {})["https://payroll.example.com"] == "287456"
