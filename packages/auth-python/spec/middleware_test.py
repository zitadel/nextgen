from typing import Any

import fixture

from zitadel_auth.port.transport import Request, Response


def _app() -> fixture.App:
    app = fixture.App()
    sessions = app.auth.middleware()

    def who(request: Request, context: Any) -> Response:
        user = "" if context.session is None else context.session.user_id
        return Response(200, body=f"user={user}".encode())

    app.pages["/who"] = lambda request: sessions.handle(request, who)
    return app


def test_TheMiddlewareKeepsTheSessionOfARequest() -> None:
    app = _app()
    before = app.get("/who")[2]
    app.get("/auth/login")
    assert (before, app.get("/who")[2]) == ("user=", "user=ada")


def test_TheMiddlewareTreatsAChangedCookieAsAGuest() -> None:
    app = _app()
    app.get("/auth/login")
    changed = "; ".join(f"{c.name}=x{c.value}" for c in app.jar)
    assert app.send("/who", headers={"cookie": changed})[2] == "user="
