"""A web application with the hosted login of ZITADEL."""

import html
import os

import uvicorn
from starlette.applications import Starlette
from starlette.requests import Request
from starlette.responses import HTMLResponse, PlainTextResponse
from starlette.routing import Route

from zitadel_auth.auth import ZitadelAuth
from zitadel_auth.config.config import ZitadelAuthConfig
from zitadel_auth.integrations.starlette import install, require

# The login page loads the web component, which talks to ZITADEL through the
# proxy of the library.
PAGE = """<!doctype html>
<meta charset="utf-8">
<title>Sign in</title>
<script type="module" src="https://cdn.jsdelivr.net/npm/@zitadel/components"></script>
<zitadel-login variant="page" proxy-path="/__nextgen" project-id="%s"></zitadel-login>
"""

auth = ZitadelAuth(ZitadelAuthConfig.from_env(os.environ))
signed_in = require(auth.guards.login())
signed_out = require(auth.guards.signed_out("/"))


async def login(request: Request) -> HTMLResponse:
    await signed_out(request)
    return HTMLResponse(PAGE % html.escape(auth.config.project_id or ""))


async def home(request: Request) -> PlainTextResponse:
    session = (await signed_in(request)).session
    assert session is not None
    name = session.display or session.identifier or session.user_id
    return PlainTextResponse(f"Hello {name}\n")


app = Starlette(routes=[Route("/login", login), Route("/", home)])
install(app, auth)

if __name__ == "__main__":
    uvicorn.run(app, host="localhost", port=3000)
