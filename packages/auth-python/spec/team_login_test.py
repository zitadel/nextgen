from urllib.parse import parse_qs, urlsplit

import fixture

from zitadel_auth.login.login import ZitadelLoginStartOptions


def _scope(**options: str) -> str:
    start = ZitadelLoginStartOptions(**options)
    redirect = fixture.App().auth.login.start(start)
    return parse_qs(urlsplit(redirect.location).query)["scope"][0]


def test_ALoginForATeamAsksForTheTeam() -> None:
    assert "urn:zitadel:iam:org:id:acme" in _scope(team="acme")


def test_GivesASessionOfThatTeam() -> None:
    app = fixture.App()
    app.protect()
    app.get("/auth/login?team=acme&return_to=/orders")
    assert app.get("/orders")[2] == "ada"


def test_IsRefusedWhenTheServerAnswersForAnotherTeam() -> None:
    assert fixture.App().get("/auth/login?team=other")[0] >= 400


def test_AsksForNoTeamWhenNoneIsNamed() -> None:
    assert "urn:zitadel:iam:org:id:" not in _scope()
