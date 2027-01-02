"""An HTTP API that accepts ZITADEL access tokens of users with the role admin."""

import os

import uvicorn
from starlette.applications import Starlette
from starlette.requests import Request
from starlette.responses import PlainTextResponse, Response
from starlette.routing import Route

from zitadel_auth.auth import ZitadelAuth
from zitadel_auth.config.config import ZitadelAuthConfig
from zitadel_auth.identifier.identifier import ZitadelRole
from zitadel_auth.integrations.starlette import install, require, to_starlette

auth = ZitadelAuth(ZitadelAuthConfig.from_env(os.environ))
# The audience of the token when it is not the address of the API, for example
# the ID of a ZITADEL project.
audience = os.environ.get("API_AUDIENCE")
api = auth.resource(
    "http://localhost:3001",
    roles=[ZitadelRole("admin")],
    audiences=[audience] if audience else [],
)
allowed = require(api.guard())


async def metadata(request: Request) -> Response:
    return to_starlette(api.document.to_response())


async def orders(request: Request) -> PlainTextResponse:
    caller = (await allowed(request)).principal
    assert caller is not None
    return PlainTextResponse(f"Orders of {caller.id}\n")


app = Starlette(
    routes=[Route("/.well-known/oauth-protected-resource", metadata), Route("/orders", orders)]
)
app.router.redirect_slashes = False
install(app, auth)

if __name__ == "__main__":
    uvicorn.run(app, host="localhost", port=3001)
