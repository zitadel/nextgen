import fixture

from zitadel_auth.guard.guard import wrap
from zitadel_auth.identifier.identifier import ZitadelRole, ZitadelScope
from zitadel_auth.port.transport import Response
from zitadel_auth.resource.verifier import ZitadelRemoteVerifier


def test_AcceptsTheTokenOfTheLoginAndRefusesOthers() -> None:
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


def test_RefusesAServiceWhereOnlyUsersMayCall() -> None:
    app = fixture.App()
    app.protect()
    token = app.get("/orders")[1]["x-token"]
    remote = ZitadelRemoteVerifier(app.auth.token_client)
    guard = app.auth.resource(fixture.API, verifier=remote, callers=("user",)).guard()
    app.pages["/api"] = wrap(guard, lambda request, context: Response(204))
    assert app.send("/api", headers={"authorization": f"Bearer {token}"})[0] == 403


def test_NamesTheScopeThatIsMissing() -> None:
    app = fixture.App()
    guard = app.auth.resource(
        fixture.API, callers=("user", "service"), scopes=[ZitadelScope("orders:write")]
    ).guard()
    app.pages["/api"] = wrap(guard, lambda request, context: Response(204))
    token = app.auth.tokens.service(resource=fixture.API).token().reveal()
    status, headers, _, _ = app.send("/api", headers={"authorization": f"Bearer {token}"})
    assert status == 403
    assert 'scope="orders:write"' in headers["www-authenticate"]


def test_StartsNoLoginAtAnAPIGuard() -> None:
    app = fixture.App()
    guard = app.auth.resource(fixture.API).guard()
    app.pages["/api"] = wrap(guard, lambda request, context: Response(204))
    status, headers, _, _ = app.send("/api")
    assert status == 401
    assert "location" not in headers
