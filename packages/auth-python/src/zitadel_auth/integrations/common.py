"""What every web adapter does with a request."""

from __future__ import annotations

from collections.abc import Callable, Iterable
from dataclasses import dataclass, field
from urllib.parse import urlsplit

from zitadel_auth.auth import ZitadelAuth
from zitadel_auth.failure.failure import ZitadelAuthError
from zitadel_auth.guard.guard import (
    ZitadelGuard,
    ZitadelGuardContext,
    decide,
    instance_of,
    keep_caller,
    refused_response,
    session_cookies,
    with_session_cookies,
)
from zitadel_auth.port.transport import Headers, Request, Response
from zitadel_auth.proxy.proxy import HOSTED_PROXY_PATH, WELL_KNOWN_PATH

# One byte above the limit of the proxy, so that it still answers 413.
MAX_BODY = (1 << 20) + 1


def build_request(
    scheme: str,
    host: str,
    path: str,
    query: str,
    method: str,
    headers: Iterable[tuple[str, str]],
    body: bytes,
    peer: str | None,
) -> Request:
    # A Host header must never move the path or add a user to the address.
    if any(char in host for char in "/?#\\@"):
        host = "invalid.invalid"
    url = f"{scheme}://{host}{path or '/'}" + (f"?{query}" if query else "")
    request = Request(url, method, Headers(headers), body)
    request.__dict__["_zitadel_peer"] = peer
    return request


class ZitadelWeb:
    """Answers the routes of the login and keeps the session cookies current."""

    def __init__(self, auth: ZitadelAuth) -> None:
        self.auth = auth
        self._routes: Callable[[Request], Response] | None = None
        self._base = "/auth/"
        try:
            self._routes = auth.routes()
        except ZitadelAuthError as error:
            # An application that only protects APIs has no web login.
            if error.code != "config_invalid" or auth.config.redirect_url is not None:
                raise
        redirect = auth.config.redirect_url
        if redirect is not None and auth.config.project_secret is None:
            path = urlsplit(redirect).path
            self._base = path[: path.rfind("/") + 1]

    def owns(self, path: str) -> bool:
        if self._routes is None:
            return False
        hosted = self.auth.config.project_secret is not None and not self.auth.config.client_id
        if hosted and (
            path.startswith(f"{HOSTED_PROXY_PATH}/") or path.startswith(WELL_KNOWN_PATH)
        ):
            return True
        names = ("login", "callback", "logout", "logout/callback", "backchannel-logout")
        receivers = self.auth.options.logout_receivers or {}
        return path.startswith(self._base) and path[len(self._base) :] in (*names, *receivers)

    def handle(self, request: Request) -> Response:
        assert self._routes is not None
        return self._routes(request)


@dataclass
class ZitadelChecked:
    """The answer of a guard: a ``response`` to send, or a ``context`` to go on with."""

    context: ZitadelGuardContext | None = None
    response: Response | None = None
    headers: list[tuple[str, str]] = field(default_factory=list)


def check(
    guard: ZitadelGuard, request: Request, earlier: ZitadelGuardContext | None = None
) -> ZitadelChecked:
    """``earlier`` is the context of a guard that already ran for this request."""
    instance = None if earlier is None else earlier.instance
    keep_caller(request, None if earlier is None else earlier.principal, instance)
    result = decide(guard, request)
    if result.kind != "proceed":
        return ZitadelChecked(response=refused_response(request, result))
    # The headers that the answer of the handler must carry.
    added = with_session_cookies(
        Response(200, Headers(list(result.headers or ()))), session_cookies(request)
    )
    return ZitadelChecked(
        context=earlier
        if earlier is not None and result.principal is None
        else ZitadelGuardContext(
            result.principal,
            result.session,
            instance=instance or result.owner or instance_of(guard),
        ),
        headers=list(added.headers),
    )
