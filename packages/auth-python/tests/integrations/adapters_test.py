import asyncio
from collections.abc import Iterator, MutableMapping
from typing import Any

import django
from django.conf import settings
from fastapi import Depends, FastAPI
from fastapi import Response as FastAPIResponse
from fastapi.testclient import TestClient
from flask import Flask, make_response

from zitadel_auth.auth import ZitadelAuth
from zitadel_auth.config.config import ZitadelAuthConfig
from zitadel_auth.guard.guard import ZitadelProceed
from zitadel_auth.integrations import fastapi as zitadel_fastapi
from zitadel_auth.integrations import flask as zitadel_flask
from zitadel_auth.integrations.asgi import respond
from zitadel_auth.integrations.wsgi import guarded
from zitadel_auth.port.transport import Headers, Response, Stream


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
    _fastapi_keeps_the_cookie_of_the_handler()


def test_FlaskRefusesWithoutAToken() -> None:
    auth, app = _auth(), Flask(__name__)
    zitadel_flask.install(app, auth)

    @app.get("/orders")
    @zitadel_flask.require(auth.resource("https://api.example.com").guard())
    def orders() -> str:
        return "orders"

    assert app.test_client().get("/orders").status_code == 401
    _flask_keeps_the_cookie_of_the_handler()
    _wsgi_keeps_the_cookie_of_the_handler()


def test_DjangoRefusesWithoutAToken() -> None:
    if not settings.configured:
        settings.configure(ALLOWED_HOSTS=["testserver"])
        django.setup()
    from django.test import RequestFactory

    from zitadel_auth.integrations.django import require

    view = require(_auth().resource("https://api.example.com").guard())(lambda request: None)
    assert view(RequestFactory().get("/orders")).status_code == 401
    _django_keeps_the_cookie_of_the_handler()


class _Adding:
    """Lets every request pass and asks for two cookies."""

    name = "adding"

    def decide(self, request: Any, context: Any = None) -> Any:
        headers = (("set-cookie", "s=guard"), ("set-cookie", "o=guard"))
        return ZitadelProceed(headers=Headers(headers))


_KEPT = ["o=guard", "s=handler"]


def _names_and_values(cookies: list[str]) -> list[str]:
    return sorted(one.split(";")[0] for one in cookies)


def _fastapi_keeps_the_cookie_of_the_handler() -> None:
    auth, app = _auth(), FastAPI()
    zitadel_fastapi.install(app, auth)

    @app.get("/orders", dependencies=[Depends(zitadel_fastapi.require(_Adding()))])
    def orders(response: FastAPIResponse) -> str:
        response.set_cookie("s", "handler")
        return "orders"

    answer = TestClient(app).get("/orders")
    assert _names_and_values(answer.headers.get_list("set-cookie")) == _KEPT


def _flask_keeps_the_cookie_of_the_handler() -> None:
    app = Flask(__name__)

    @app.get("/orders")
    @zitadel_flask.require(_Adding())
    def orders() -> Any:
        answer = make_response("orders")
        answer.set_cookie("s", "handler")
        return answer

    answer = app.test_client().get("/orders")
    assert _names_and_values(answer.headers.getlist("set-cookie")) == _KEPT


def _wsgi_keeps_the_cookie_of_the_handler() -> None:
    def application(environ: Any, start_response: Any) -> list[bytes]:
        start_response("200 OK", [("set-cookie", "s=handler")])
        return [b""]

    sent: list[tuple[str, str]] = []
    guarded(_Adding(), application)(
        {"REQUEST_METHOD": "GET", "PATH_INFO": "/orders", "wsgi.url_scheme": "https"},
        lambda status, headers, exc_info=None: sent.extend(headers),
    )
    assert _names_and_values([v for n, v in sent if n == "set-cookie"]) == _KEPT


def _django_keeps_the_cookie_of_the_handler() -> None:
    from django.http import HttpResponse
    from django.test import RequestFactory

    from zitadel_auth.integrations.django import require

    def view(request: Any) -> HttpResponse:
        answer = HttpResponse()
        answer.set_cookie("s", "handler")
        return answer

    answer = require(_Adding())(view)(RequestFactory().get("/orders"))
    assert {name: one.value for name, one in answer.cookies.items()} == {
        "s": "handler",
        "o": "guard",
    }


def test_AStreamIsTakenOnlyAsFastAsTheClientTakesIt() -> None:
    taken: list[int] = []

    class Counted(Stream):
        def __iter__(self) -> Iterator[bytes]:
            for number in range(100):
                taken.append(number)
                yield b"x"

    async def run() -> None:
        held = asyncio.Event()

        async def send(message: MutableMapping[str, Any]) -> None:
            if message["type"] == "http.response.body":
                await held.wait()

        answer = asyncio.ensure_future(respond(Response(200, Headers(), stream=Counted()), send))
        await asyncio.sleep(0.2)
        assert len(taken) < 20
        held.set()
        await answer
        assert len(taken) == 100

    asyncio.run(run())
