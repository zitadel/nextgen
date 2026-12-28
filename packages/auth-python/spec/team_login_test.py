from urllib.parse import parse_qs, urlsplit

import fixture

from zitadel_auth.login.login import ZitadelLoginStartOptions


def _scope(**options: str) -> str:
    start = ZitadelLoginStartOptions(**options)
    redirect = fixture.App().auth.login.start(start)
    return parse_qs(urlsplit(redirect.location).query)["scope"][0]


def test_ALoginForATeamAsksForTheTeam() -> None:
    assert "urn:zitadel:iam:org:id:acme" in _scope(team="acme")


def test_ALoginWithoutATeamAsksForNone() -> None:
    assert "urn:zitadel:iam:org:id:" not in _scope()
