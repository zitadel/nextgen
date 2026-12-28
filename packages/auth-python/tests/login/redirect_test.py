from urllib.parse import parse_qs, parse_qsl, urlsplit

import pytest
import vectors

from zitadel_auth.config.config import ZitadelSignInOptions
from zitadel_auth.credential.sealer import ZitadelSealer
from zitadel_auth.credential.token import ZitadelSecret
from zitadel_auth.internal.text import parse_json
from zitadel_auth.login.redirect import (
    ZitadelLoginAttempt,
    ZitadelReturnTo,
    login_page_url,
    pending_sign_in,
)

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
