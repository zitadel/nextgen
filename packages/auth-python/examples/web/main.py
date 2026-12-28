"""A web application that logs users in with ZITADEL and shows a protected page."""

import os

import uvicorn
from starlette.applications import Starlette
from starlette.requests import Request
from starlette.responses import PlainTextResponse
from starlette.routing import Route

from zitadel_auth.auth import ZitadelAuth
from zitadel_auth.config.config import ZitadelAuthConfig
from zitadel_auth.credential.sealer import ZitadelSealer
from zitadel_auth.integrations.starlette import install, require
from zitadel_auth.options import ZitadelAuthOptions
from zitadel_auth.port.port import system_clock
from zitadel_auth.session.sources import ZitadelMemoryStore, ZitadelStoredSession

config = ZitadelAuthConfig.from_env(os.environ)
# Sessions live in a store, so that a logout message of the server can end them.
# The memory store is for development. Use a database in production.
assert config.lifetime is not None
sessions = ZitadelStoredSession(
    store=ZitadelMemoryStore(),
    sealer=ZitadelSealer(config.secrets),
    lifetime=config.lifetime,
    clock=system_clock,
)
auth = ZitadelAuth(config, ZitadelAuthOptions(session_source=sessions))
signed_in = require(auth.guards.login())


async def home(request: Request) -> PlainTextResponse:
    session = (await signed_in(request)).session
    assert session is not None
    return PlainTextResponse(f"Hello {session.user_id}\n")


# For the local try only: it shows the access token, so that you can call the API
# and the MCP server with curl. Do not copy it into a real app.
async def token(request: Request) -> PlainTextResponse:
    session = (await signed_in(request)).session
    assert session is not None
    return PlainTextResponse(f"{session.access_token().reveal()}\n")


app = Starlette(routes=[Route("/", home), Route("/token", token)])
install(app, auth)

if __name__ == "__main__":
    uvicorn.run(app, host="localhost", port=3000)
