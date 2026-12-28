"""A fake issuer with an application, shared by the tests."""

from __future__ import annotations

import json
from typing import Any
from urllib.parse import parse_qs, urlencode, urlsplit

from zitadel_auth.auth import ZitadelAuth
from zitadel_auth.failure.failure import ZitadelAuthError
from zitadel_auth.options import ZitadelAuthOptions
from zitadel_auth.port.web import Headers, Request, Response
from zitadel_auth.testkit.issuer import ZitadelFakeIssuer

APP = "https://app.example.com"


def world(config: dict[str, Any] | None = None, **options: Any) -> tuple[Any, Any]:
    issuer = ZitadelFakeIssuer()
    options.setdefault("transport", issuer)
    options.setdefault("clock", issuer.clock)
    return issuer, ZitadelAuth(issuer.config(**(config or {})), ZitadelAuthOptions(**options))


def code_of(work: Any) -> str | None:
    try:
        work()
    except ZitadelAuthError as error:
        return str(error.code)
    return None


def answer(body: Any, status: int = 200, headers: dict[str, str] | None = None) -> Response:
    return Response(status, Headers(headers or {}), json.dumps(body).encode())


def cookie_header(cookies: Any) -> str:
    pairs = [c.split(";")[0] for c in cookies]
    return "; ".join(p for p in pairs if not p.endswith("="))


def get(path: str, cookies: Any = (), headers: dict[str, str] | None = None) -> Request:
    all_headers = Headers(headers or {})
    if cookies:
        all_headers.set("cookie", cookie_header(cookies))
    return Request(f"{APP}{path}", "GET", all_headers)


def post(path: str, form: dict[str, str] | None = None, cookies: Any = (),
         headers: dict[str, str] | None = None) -> Request:
    all_headers = Headers({"content-type": "application/x-www-form-urlencoded",
                           "origin": APP, **(headers or {})})
    if cookies:
        all_headers.set("cookie", cookie_header(cookies))
    return Request(f"{APP}{path}", "POST", all_headers, urlencode(form or {}).encode())


def bearer(token: str, path: str = "/api") -> Request:
    return Request(f"{APP}{path}", "GET", Headers({"authorization": f"Bearer {token}"}))


def query(address: str) -> dict[str, str]:
    return {k: v[0] for k, v in parse_qs(urlsplit(address).query).items()}


def log_in(issuer: Any, auth: Any, start: Any = None) -> Any:
    """The whole login at the fake issuer; returns the login result."""
    redirect = auth.login.start(start)
    back = issuer(Request(redirect.location)).headers.get("location")
    callback = Request(back, "GET", Headers({"cookie": cookie_header(redirect.cookies)}))
    return auth.login.finish(callback)
