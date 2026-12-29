import fixture

from zitadel_auth.guard.guard import wrap
from zitadel_auth.port.transport import Response


def _app(**options: object) -> fixture.App:
    app = fixture.App()
    guard = app.auth.resource(fixture.API, **options).guard()
    app.pages["/api"] = wrap(guard, lambda request, context: Response(200))
    return app


def test_IsAProblemDocumentWhenTheApiAsksForIt() -> None:
    status, headers, _, _ = _app(problem_details=True).get("/api")
    assert status == 401
    assert headers["content-type"] == "application/problem+json"
    assert "Bearer" in headers["www-authenticate"]


def test_ARefusalHasNoBodyWithoutTheOption() -> None:
    status, _, body, _ = _app().get("/api")
    assert (status, body) == (401, "")
