"""Logout of the application, at the issuer, and the back-channel logout of the issuer."""

from __future__ import annotations

import contextlib
import hashlib
import hmac
import math
from collections.abc import Callable
from dataclasses import dataclass
from typing import Protocol
from urllib.parse import parse_qs, parse_qsl, urlencode, urljoin, urlsplit, urlunsplit

from zitadel_auth.authorize.authorize import random_value
from zitadel_auth.config.config import ZitadelAuthConfig
from zitadel_auth.credential.sealer import ZitadelSealer
from zitadel_auth.failure.failure import ZitadelAuthError, config_invalid
from zitadel_auth.grant.grant import ZitadelTokenClient
from zitadel_auth.internal.text import b64url
from zitadel_auth.jose.jose import ZitadelAlgorithm, ZitadelJwt, has_type_or_none
from zitadel_auth.jose.keyset import ZitadelKeySet
from zitadel_auth.login.redirect import ZitadelRedirect, ZitadelReturnTo
from zitadel_auth.metadata.metadata import ZitadelServerMetadata
from zitadel_auth.port.port import ZitadelServices
from zitadel_auth.port.transport import Headers, Request, Response
from zitadel_auth.session.session import ZitadelSessions
from zitadel_auth.session.sources import (
    ZitadelSessionIndex,
    cookie_name,
    read_cookies,
    set_cookie,
)
from zitadel_auth.telemetry.telemetry import ZitadelAttributes, observe, server

_EVENT = "http://schemas.openid.net/event/backchannel-logout"
_STATE_NAME = "zitadel-logout"


def _local_return(value: str | None, redirect_url: str, fallback: str) -> str:
    # A browser reads "//" and "/\" as the start of another site, so this is the last check.
    path = ZitadelReturnTo.resolve(value, redirect_url, fallback)
    local = path.startswith("/") and not path.startswith(("//", "/\\"))
    return path if local else fallback


@dataclass(frozen=True)
class ZitadelLogoutStartOptions:
    return_to: str | None = None
    revoke_tokens: bool = False


class ZitadelLogoutReceiver(Protocol):
    def receive(self, request: Request) -> Response: ...


@dataclass(frozen=True)
class ZitadelLogoutTarget:
    user_id: str | None = None
    server_session_id: str | None = None


@dataclass(kw_only=True)
class ZitadelLogoutParts:
    config: ZitadelAuthConfig
    services: ZitadelServices
    metadata: Callable[[], ZitadelServerMetadata]
    keys: Callable[[], ZitadelKeySet]
    sessions: ZitadelSessions
    token_client: ZitadelTokenClient
    algorithms: tuple[ZitadelAlgorithm, ...] | None = None
    sealer: ZitadelSealer | None = None
    index: ZitadelSessionIndex | None = None
    warn: Callable[[Exception], None] | None = None


class _BackChannelReceiver:
    def __init__(self, parts: ZitadelLogoutParts, index: ZitadelSessionIndex) -> None:
        self._parts = parts
        self._index = index

    def receive(self, request: Request) -> Response:
        attributes = {ZitadelAttributes.LOGOUT_KIND: "back_channel"}
        with observe(ZitadelAttributes.SPAN_LOGOUT_RECEIVE, attributes):
            return self._receive(request)

    def _receive(self, request: Request) -> Response:
        def answer(status: int) -> Response:
            return Response(status, Headers({"cache-control": "no-store"}))

        if request.method != "POST":
            return answer(405)
        try:
            target, mark, life = self._read(request)
            cache = self._parts.services.cache
            # Added in one step, so that of two equal messages only one is accepted.
            if not cache.add_if_absent(mark, life):
                raise ZitadelAuthError("proof_repeated")
            try:
                if target.server_session_id is not None:
                    self._index.delete_by_server_session(target.server_session_id)
                elif target.user_id is not None:
                    self._index.delete_by_user(target.user_id)
            except Exception:
                # A failed delete can be sent again. The entry ends after a second.
                with contextlib.suppress(Exception):
                    cache.put(mark, "", 1)
                raise
            return answer(200)
        except ZitadelAuthError as error:
            # 400 tells the server that the message is wrong, 503 that it can try again.
            return answer(503 if error.temporary else 400)
        except Exception:
            return answer(503)

    def _read(self, request: Request) -> tuple[ZitadelLogoutTarget, str, int]:
        config, services = self._parts.config, self._parts.services
        # Anybody can call the back-channel address, so its body is limited.
        if len(request.body) > 1024 * 1024:
            raise ZitadelAuthError("token_invalid")
        form = parse_qs(request.body.decode("utf-8", "replace"))
        token = next(iter(form.get("logout_token", [])), "")
        if not token:
            raise ZitadelAuthError("token_invalid")
        metadata = self._parts.metadata()
        keys = self._parts.keys()
        leeway = 60 if config.leeway_seconds is None else config.leeway_seconds
        # ZITADEL v4 sends the type `JWT`, the standard says `logout+jwt`.
        claims = ZitadelJwt(
            clock=services.clock, leeway_seconds=leeway, algorithms=self._parts.algorithms
        ).verify(
            token,
            keys.keys,
            issuer=metadata.issuer,
            audiences=[str(config.client_id)],
        )
        events = claims.get("events")
        sub, sid, jti, iat = (claims.get(k) for k in ("sub", "sid", "jti", "iat"))
        if (
            not has_type_or_none(token, ("logout+jwt", "jwt"))
            or not isinstance(events, dict)
            or not isinstance(events.get(_EVENT), dict)
            or "nonce" in claims
            or type(iat) not in (int, float)
            or not isinstance(jti, str)
            or (not isinstance(sub, str) and not isinstance(sid, str))
        ):
            raise ZitadelAuthError("token_invalid")
        digest = hashlib.sha256(f"{metadata.issuer}\n{jti}".encode()).digest()
        mark = f"zitadel:replay:logout:{b64url(digest)}"
        exp = claims.get("exp")
        until = float(exp) if isinstance(exp, int | float) else 0.0
        life = max(math.ceil(until - services.clock.now() + leeway), 1)
        target = ZitadelLogoutTarget(
            sub if isinstance(sub, str) else None, sid if isinstance(sid, str) else None
        )
        return target, mark, life


class ZitadelLogout:
    def __init__(self, parts: ZitadelLogoutParts) -> None:
        self._parts = parts

    def start(
        self, request: Request, logout: ZitadelLogoutStartOptions | None = None
    ) -> ZitadelRedirect:
        logout = logout or ZitadelLogoutStartOptions()
        attributes = {
            ZitadelAttributes.LOGOUT_REVOKE: logout.revoke_tokens,
            **server(self._parts.config.issuer),
        }
        with observe(ZitadelAttributes.SPAN_LOGOUT_START, attributes):
            return self._start(request, logout)

    def _warn(self, error: Exception) -> None:
        if self._parts.warn:
            self._parts.warn(error)

    def _start(self, request: Request, logout: ZitadelLogoutStartOptions) -> ZitadelRedirect:
        parts = self._parts
        config, sessions = parts.config, parts.sessions
        hosted = sessions.hosted
        fallback = config.default_return_to or "/"
        # The hosted session ends at ZITADEL, also when its check fails.
        if hosted is not None:
            base = config.redirect_url or hosted.origin(request) + "/"
            return ZitadelRedirect(
                _local_return(logout.return_to, base, fallback),
                tuple(hosted.sign_out(request)),
            )
        redirect_url = self._redirect_url()
        return_to = _local_return(logout.return_to, redirect_url, fallback)
        try:
            session = sessions.load(request)
        except ZitadelAuthError as error:
            if error.code != "renewal_refused":
                raise
            session = None
        if session is None:
            return ZitadelRedirect(return_to)
        if logout.revoke_tokens:
            for tokens in [session.tokens, *session.resource_tokens.values()]:
                for token in (tokens.refresh_token, tokens.access_token):
                    if token is not None:
                        # The local session ends also when the server refuses.
                        try:
                            parts.token_client.revoke(token)
                        except Exception as error:
                            self._warn(error)
        cookies = list(sessions.end(session))
        # The cookies must be cleared also when the server cannot be asked.
        try:
            endpoint = parts.metadata().end_session_endpoint
        except Exception as error:
            self._warn(error)
            endpoint = None
        # A session without an ID token ends with `end`.
        if endpoint is None or session.tokens.id_token is None:
            return ZitadelRedirect(return_to, tuple(cookies))
        secure = redirect_url.startswith("https:")
        state = random_value(parts.services.random)
        sealed = self._sealer().seal("logout", f"{state}\n{return_to}")
        cookies.append(set_cookie(cookie_name(_STATE_NAME, secure), sealed, 600, secure))
        url = urlsplit(endpoint)
        values = {
            "client_id": config.client_id,
            "id_token_hint": session.tokens.id_token.reveal(),
            "post_logout_redirect_uri": urljoin(redirect_url, "logout/callback"),
            "state": state,
        }
        query = [(k, v) for k, v in parse_qsl(url.query, keep_blank_values=True) if k not in values]
        query += [(k, str(v)) for k, v in values.items() if v is not None]
        location = urlunsplit(url._replace(query=urlencode(query, safe="*")))
        return ZitadelRedirect(location, tuple(cookies))

    def finish(self, request: Request) -> ZitadelRedirect:
        redirect_url = self._redirect_url()
        secure = redirect_url.startswith("https:")
        name = cookie_name(_STATE_NAME, secure)
        stored = read_cookies(request).get(name)
        plain = None if stored is None else self._sealer().open("logout", stored)
        state, _, return_to = (plain or "").partition("\n")
        sent = next(iter(request.query.get("state", [])), "")
        if not state or not hmac.compare_digest(sent.encode(), state.encode()):
            raise ZitadelAuthError("callback_invalid")
        fallback = self._parts.config.default_return_to or "/"
        return ZitadelRedirect(
            _local_return(return_to, redirect_url, fallback), (set_cookie(name, "", 0, secure),)
        )

    def back_channel(self) -> ZitadelLogoutReceiver:
        if self._parts.index is None:
            raise config_invalid("sessionSource")
        return _BackChannelReceiver(self._parts, self._parts.index)

    def _sealer(self) -> ZitadelSealer:
        if self._parts.sealer is None:
            raise config_invalid("secrets")
        return self._parts.sealer

    def _redirect_url(self) -> str:
        if self._parts.config.redirect_url is None:
            raise config_invalid("redirectUrl")
        return self._parts.config.redirect_url
