import django
from django.conf import settings
from fastapi import Depends, FastAPI
from fastapi.testclient import TestClient
from flask import Flask

from zitadel_auth.auth import ZitadelAuth
from zitadel_auth.config.config import ZitadelAuthConfig
from zitadel_auth.integrations import fastapi as zitadel_fastapi
from zitadel_auth.integrations import flask as zitadel_flask


def _auth() -> ZitadelAuth:
    return ZitadelAuth(ZitadelAuthConfig(issuer="https://zitadel.example.com", client_id="app"))


def test_FastAPIRefusesWithoutAToken() -> None:
    auth, app = _auth(), FastAPI()
    zitadel_fastapi.install(app, auth)
    guard = auth.resource("https://api.example.com").guard()

    @app.get("/orders", dependencies=[Depends(zitadel_fastapi.require(guard))])
    def orders() -> str:
        return "orders"

    answer = TestClient(app).get("/orders")
    assert answer.status_code == 401
    assert answer.headers["www-authenticate"].startswith("Bearer resource_metadata=")


def test_FlaskRefusesWithoutAToken() -> None:
    auth, app = _auth(), Flask(__name__)
    zitadel_flask.install(app, auth)

    @app.get("/orders")
    @zitadel_flask.require(auth.resource("https://api.example.com").guard())
    def orders() -> str:
        return "orders"

    assert app.test_client().get("/orders").status_code == 401


def test_DjangoRefusesWithoutAToken() -> None:
    if not settings.configured:
        settings.configure(ALLOWED_HOSTS=["testserver"])
        django.setup()
    from django.test import RequestFactory

    from zitadel_auth.integrations.django import require

    view = require(_auth().resource("https://api.example.com").guard())(lambda request: None)
    assert view(RequestFactory().get("/orders")).status_code == 401
