import fixture
import pytest

from zitadel_auth.failure.failure import ZitadelAuthError
from zitadel_auth.guard.guard import refused_response
from zitadel_auth.logout.logout import ZitadelLogoutStartOptions
from zitadel_auth.port.transport import Headers, Request, Response


def _logged_in_at_fake() -> fixture.App:
    app = fixture.faked()
    app.protect()
    assert app.get("/orders")[0] == 200
    return app


def _log_out_by_route(app: fixture.App) -> None:
    def bye(request: Request) -> Response:
        redirect = app.auth.logout.start(request, ZitadelLogoutStartOptions(revoke_tokens=True))
        return refused_response(request, redirect)

    app.pages["/bye"] = bye
    app.send("/bye", jar=app.jar)


def test_AJobRevokesItsToken() -> None:
    app = fixture.App()
    app.auth.tokens.revoke(app.auth.tokens.service(resource=fixture.API).token())


def test_ATokenThatCannotBeRevokedIsReported() -> None:
    faults = fixture.Faults()
    app = fixture.App(transport=faults)
    token = app.auth.tokens.service(resource=fixture.API).token()
    faults.down = True
    with pytest.raises(ZitadelAuthError, match="server_unavailable"):
        app.auth.tokens.revoke(token)


def test_TellsTheServerToDropTheToken() -> None:
    app = fixture.faked()
    token = app.auth.tokens.service().token()
    app.auth.tokens.revoke(token)
    assert token.reveal() in app.fake.revoked


def test_RevokesTheRefreshTokenOfTheSession() -> None:
    app = _logged_in_at_fake()
    _log_out_by_route(app)
    assert app.fake.revoked


def test_RevokesTheTokensAtTheLogoutRoute() -> None:
    app = _logged_in_at_fake()
    app.send("/auth/logout", "POST", jar=app.jar)
    assert app.fake.revoked


def test_EndsTheSessionAlthoughTheTokenCouldNotBeRevoked() -> None:
    app = _logged_in_at_fake()
    app.fake.answers["/revoke"] = lambda: Response(503)
    _log_out_by_route(app)
    assert app.send("/orders", jar=app.jar)[0] == 302


def test_FailsWhenTheServerRefusesToRevoke() -> None:
    app = fixture.faked()
    token = app.auth.tokens.service().token()
    app.fake.answers["/revoke"] = lambda: Response(
        400,
        Headers({"content-type": "application/json"}),
        b'{"error":"unsupported_token_type"}',
    )
    with pytest.raises(ZitadelAuthError) as raised:
        app.auth.tokens.revoke(token)
    assert raised.value.code == "server_refused"
