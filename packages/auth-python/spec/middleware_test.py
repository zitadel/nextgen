from typing import Any

import fixture

from zitadel_auth.guard.guard import wrap
from zitadel_auth.port.transport import Request, Response


def _app() -> fixture.App:
    app = fixture.App()
    sessions = app.auth.middleware()

    def who(request: Request, context: Any) -> Response:
        user = "" if context.session is None else context.session.user_id
        return Response(200, body=f"user={user}".encode())

    app.pages["/who"] = lambda request: sessions.handle(request, who)
    return app


def test_GivesTheSessionToTheApplication() -> None:
    app = _app()
    before = app.get("/who")[2]
    app.get("/auth/login")
    assert (before, app.get("/who")[2]) == ("user=", "user=ada")


def test_TheMiddlewareTreatsAChangedCookieAsAGuest() -> None:
    app = _app()
    app.get("/auth/login")
    changed = "; ".join(f"{c.name}=x{c.value}" for c in app.jar)
    assert app.send("/who", headers={"cookie": changed})[2] == "user="


def test_ReachesTheHandlerAsAGuest() -> None:
    assert _app().get("/who")[2] == "user="


def test_LogsInGivesTheSessionAndLogsOut() -> None:
    app = _app()
    assert app.get("/who")[2] == "user="
    app.get("/auth/login")
    assert app.get("/who")[2] == "user=ada"
    assert app.send("/auth/logout", "POST", jar=app.jar)[0] == 303
    assert not any("session" in cookie.name for cookie in app.jar)


def test_GuardsAnAPIAndLeavesTheBodyToTheHandler() -> None:
    app = fixture.App()
    guard = app.auth.resource(fixture.API).guard()
    app.pages["/api"] = wrap(guard, lambda request, context: Response(200, body=request.body))
    assert app.send("/api", "POST", body=b"hello")[0] == 401
    token = app.auth.tokens.service(resource=fixture.API).token().reveal()
    headers = {"authorization": f"Bearer {token}"}
    assert app.send("/api", "POST", headers, body=b"hello")[2] == "hello"
