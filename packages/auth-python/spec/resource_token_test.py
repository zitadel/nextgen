from typing import Any
from urllib.parse import parse_qs, urlsplit

import fixture

from zitadel_auth.dialect.dialect import ZitadelV5Dialect
from zitadel_auth.failure.failure import ZitadelAuthError
from zitadel_auth.guard.guard import wrap
from zitadel_auth.login.login import ZitadelLoginStartOptions
from zitadel_auth.port.transport import Headers, Request, Response

_BILLING = "https://billing.example.com"


def _billed(issuer: str, resource: str) -> tuple[fixture.Faults, str]:
    """Logs in for the billing API, then asks for a token of the resource twice."""
    faults = fixture.Faults()
    app = fixture.App(issuer, transport=faults)

    def start(request: Request) -> Response:
        options = ZitadelLoginStartOptions(return_to="/token", resources=[_BILLING])
        found = app.auth.login.start(options, request=request)
        headers = Headers([("set-cookie", cookie) for cookie in found.cookies])
        headers.set("location", found.location)
        return Response(302, headers)

    def token(request: Request, context: Any) -> Response:
        try:
            found = app.auth.tokens.access_token_for(context.session, resource)
            found = app.auth.tokens.access_token_for(found, resource)
        except ZitadelAuthError as error:
            return Response(200, body=error.code.encode())
        got = found.access_token_for(resource)
        return Response(200, body=b"token" if got.reveal() else b"")

    app.pages["/start"] = start
    app.pages["/token"] = wrap(app.auth.guards.login(), token)
    return faults, app.get("/start")[2]


def test_ALoginGetsATokenForAnotherAPIOnce() -> None:
    faults, body = _billed("plain", _BILLING)
    assert (body, faults.renewals) == ("token", 1)


def test_ATokenForAnAPIThatTheLoginDidNotAskForIsRefused() -> None:
    faults, body = _billed("plain", "https://payroll.example.com")
    assert (body, faults.renewals) == ("config_invalid", 0)


def test_ATokenWithAnotherAudienceIsRefused() -> None:
    # This issuer of the mock server names only the orders API in "aud".
    assert _billed("zitadel", _BILLING)[1] == "token_invalid"


def test_AResourceWithoutAGrantStartsALoginForIt() -> None:
    faults = fixture.Faults("invalid_target")
    app = fixture.App("plain", transport=faults, dialect=ZitadelV5Dialect())
    found: list[str] = []

    def token(request: Request, context: Any) -> Response:
        faults.refuse = True
        session = context.session.replace(requested_resources={_BILLING: None})
        try:
            app.auth.tokens.access_token_for(session, _BILLING)
        except ZitadelAuthError as error:
            assert error.code == "login_required"
            found.append(str(error.login_url))
        return Response(200)

    app.pages["/token"] = wrap(app.auth.guards.login(), token)
    app.get("/token")
    location = app.send(found[0])[1]["location"]
    assert parse_qs(urlsplit(location).query)["resource"] == [_BILLING]
