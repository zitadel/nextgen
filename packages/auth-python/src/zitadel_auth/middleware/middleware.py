"""The session middleware and the routes of the web login."""

from __future__ import annotations

import re
from collections.abc import Callable, Mapping
from urllib.parse import parse_qs, urlsplit

from zitadel_auth.dialect.dialect import ZitadelDialect, ZitadelPrincipal
from zitadel_auth.failure.failure import ZitadelAuthError, config_invalid
from zitadel_auth.guard.guard import (
    SESSION_USER,
    ZitadelGuardContext,
    keep_caller,
    kept_caller,
    open_session,
    refusal,
    same_caller,
    session_cookies,
    with_session_cookies,
)
from zitadel_auth.identifier.identifier import ZitadelResourceUrl
from zitadel_auth.internal.text import host_of, origin
from zitadel_auth.login.login import ZitadelLogin, ZitadelLoginStartOptions
from zitadel_auth.logout.logout import (
    ZitadelLogout,
    ZitadelLogoutReceiver,
    ZitadelLogoutStartOptions,
)
from zitadel_auth.port.transport import Headers, Request, Response
from zitadel_auth.proxy.proxy import HOSTED_PROXY_PATH, WELL_KNOWN_PATH
from zitadel_auth.session.session import ZitadelSessions

_SAFE_METHODS = ("GET", "HEAD", "OPTIONS", "TRACE")


def _own_route(path: str) -> bool:
    return (
        path.startswith(f"{HOSTED_PROXY_PATH}/")
        or path.startswith(WELL_KNOWN_PATH)
        or path == "/auth/logout"
    )


class ZitadelSessionMiddleware:
    """Opens the session of every request and keeps its cookies current."""

    def __init__(
        self,
        sessions: ZitadelSessions,
        dialect: ZitadelDialect | None = None,
        *,
        instance: object | None = None,
    ) -> None:
        self._sessions = sessions
        self._dialect = dialect
        self._instance = instance

    def handle(
        self, request: Request, next: Callable[[Request, ZitadelGuardContext], Response]
    ) -> Response:
        hosted = self._sessions.hosted is not None
        if hosted and _own_route(request.path):
            return next(request, ZitadelGuardContext())
        # A cookie of another site must not act for the user, so the handler runs without one.
        if request.method not in _SAFE_METHODS and _cross_site(request, None, host_of(request.url)):
            return next(request, ZitadelGuardContext())
        session = None
        try:
            session = open_session(self._sessions, request).session
        except ZitadelAuthError as error:
            open_ = hosted and error.code == "server_unavailable"
            if not open_ and error.code != "renewal_refused":
                refused = refusal(error)
                return Response(refused.status, refused.headers)
        usable = True
        try:
            if session is not None:
                session.access_token()
        except ZitadelAuthError as error:
            usable = False
            if error.code == "try_again":
                response = Response(503, Headers({"retry-after": "5"}))
                return with_session_cookies(response, session_cookies(request))
        principal: ZitadelPrincipal | None = None
        try:
            if usable and self._dialect is not None and session is not None:
                principal = session.principal(self._dialect)
        except ZitadelAuthError:
            pass
        first = kept_caller(request)
        if first is not None and session is not None:
            same = (
                first.id == session.user_id if principal is None else same_caller(first, principal)
            )
            if not same:
                forbidden = Response(403, Headers())
                return with_session_cookies(forbidden, session_cookies(request))
        if first is None:
            keep_caller(request, principal, self._instance)
            if principal is None and session is not None:
                request.__dict__.setdefault(SESSION_USER, session.user_id)
        principal = kept_caller(request, self._instance) or principal
        answer = next(request, ZitadelGuardContext(principal, session))
        return with_session_cookies(answer, session_cookies(request))


def check_receivers(receivers: Mapping[str, ZitadelLogoutReceiver]) -> None:
    for name, receiver in receivers.items():
        if not callable(getattr(receiver, "receive", None)) or not re.fullmatch(
            r"[^/{}?#][^{}?#]*", name
        ):
            raise config_invalid("logoutReceivers")


def _redirect(location: str, cookies: tuple[str, ...], status: int) -> Response:
    headers = Headers({"location": location, "cache-control": "no-store"})
    return with_session_cookies(Response(status, headers), cookies)


_FORM_LIMIT = 16 * 1024


def _form(request: Request) -> dict[str, list[str]]:
    kind = request.headers.get("content-type") or ""
    if not kind.startswith("application/x-www-form-urlencoded") or len(request.body) > _FORM_LIMIT:
        return {}
    return parse_qs(request.body.decode("utf-8", "replace"), keep_blank_values=True)


def _cross_site(request: Request, redirect_url: str | None, host: str) -> bool:
    site = request.headers.get("sec-fetch-site")
    sent = request.headers.get("origin")
    if site is not None and site not in ("same-origin", "none"):
        return True
    if sent is None:
        return False
    if redirect_url is not None:
        return sent != origin(redirect_url)
    if site is not None:
        return False
    try:
        return "://" not in sent or host_of(sent) != host
    except ValueError:
        return True


def _first(values: Mapping[str, list[str]], name: str) -> str | None:
    return next(iter(values.get(name, [])), None)


class ZitadelRouteHandler:
    """The routes /auth/login, /auth/callback, /auth/logout and the hosted proxy."""

    def __init__(
        self,
        *,
        logout: ZitadelLogout,
        redirect_url: str | None = None,
        host: Callable[[Request], str] | None = None,
        login: ZitadelLogin | None = None,
        receivers: Mapping[str, ZitadelLogoutReceiver] | None = None,
        proxy: Callable[[Request], Response] | None = None,
    ) -> None:
        check_receivers(receivers or {})
        self._logout = logout
        self._redirect_url = redirect_url
        self._host = host or (lambda request: host_of(request.url))
        self._login = login
        self._receivers = dict(receivers or {})
        self._proxy = proxy

    def handle(self, request: Request) -> Response:
        hosted = self._proxy is not None
        callback = None if hosted else urlsplit(self._redirect_url or "").path
        base = "/auth/" if callback is None else callback[: callback.rfind("/") + 1]
        path = request.path

        def is_(name: str, method: str) -> bool:
            return path == f"{base}{name}" and request.method == method

        if self._proxy is not None and (
            path.startswith(f"{HOSTED_PROXY_PATH}/") or path.startswith(WELL_KNOWN_PATH)
        ):
            return self._proxy(request)
        login, logout = self._login, self._logout
        try:
            if (
                login is not None
                and path == callback
                and request.method == "GET"
                and not is_("logout/callback", "GET")
            ):
                finished = login.finish(request)
                return _redirect(finished.return_to, finished.cookies, 303)
            query = request.query
            if login is not None and is_("login", "GET"):
                resource = _first(query, "resource")
                try:
                    resources = (
                        () if resource is None else (ZitadelResourceUrl.from_string(resource),)
                    )
                except ZitadelAuthError:
                    return Response(400, Headers({"cache-control": "no-store"}), b"config_invalid")
                found = login.start(
                    ZitadelLoginStartOptions(
                        return_to=_first(query, "return_to"),
                        login_hint=_first(query, "login_hint"),
                        team=_first(query, "team"),
                        resources=resources,
                    ),
                    request=request,
                )
                return _redirect(found.location, found.cookies, 302)
            if is_("logout", "POST"):
                if _cross_site(request, self._redirect_url, self._host(request)):
                    return Response(403)
                return_to = _first(_form(request), "return_to")
                if return_to is None:
                    return_to = _first(query, "return_to")
                out = logout.start(
                    request,
                    ZitadelLogoutStartOptions(return_to=return_to, revoke_tokens=True),
                )
                return _redirect(out.location, out.cookies, 303)
            if not hosted and is_("logout/callback", "GET"):
                done = logout.finish(request)
                return _redirect(done.location, done.cookies, 303)
            for name, receiver in self._receivers.items():
                if path == f"{base}{name}":
                    return receiver.receive(request)
            return Response(404)
        except ZitadelAuthError as error:
            headers = Headers({"cache-control": "no-store"})
            return Response(error.http_status, headers, str(error.code).encode())
