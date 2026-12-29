import fixture

from zitadel_auth.guard.guard import wrap
from zitadel_auth.identifier.identifier import ZitadelRole
from zitadel_auth.port.transport import Response
from zitadel_auth.resource.verifier import ZitadelRemoteVerifier


def test_AnAPIAcceptsTheTokenOfTheLogin() -> None:
    app = fixture.App()
    app.protect()
    token = app.get("/orders")[1]["x-token"]
    # The mock answers introspection without the claims of the login, so its user
    # counts as a service there.
    remote = ZitadelRemoteVerifier(app.auth.token_client)
    cases = {
        "local": ({}, token, 204),
        "introspection": ({"verifier": remote, "callers": ("service",)}, token, 204),
        "role": ({"roles": (ZitadelRole("admin"),)}, token, 204),
        "missing-role": ({"roles": (ZitadelRole("owner"),)}, token, 403),
        "broken": ({}, token + "x", 401),
        "none": ({}, "", 401),
    }
    for name, (options, sent, status) in cases.items():
        guard = app.auth.resource(fixture.API, **options).guard()
        app.pages[f"/api/{name}"] = wrap(guard, lambda request, context: Response(204))
        headers = {"authorization": f"Bearer {sent}"} if sent else {}
        assert app.send(f"/api/{name}", headers=headers)[0] == status, name
