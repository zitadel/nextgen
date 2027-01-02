"""The session of a user, its stored form and how it is renewed."""

from __future__ import annotations

import math
from collections.abc import Callable, Mapping, Sequence
from dataclasses import dataclass
from typing import TYPE_CHECKING, Any, Protocol

from zitadel_auth.credential.token import ZitadelAccessToken
from zitadel_auth.dialect.dialect import ZitadelDialect, ZitadelPrincipal
from zitadel_auth.failure.failure import ZitadelAuthError
from zitadel_auth.grant.grant import (
    ZitadelTokenRenewer,
    ZitadelTokenSet,
    from_wire_tokens,
    to_wire_tokens,
)
from zitadel_auth.internal.text import parse_json, to_json
from zitadel_auth.port.port import (
    ZitadelClock,
    ZitadelLocker,
    ZitadelMemoryLocker,
    system_clock,
)
from zitadel_auth.port.transport import Request

if TYPE_CHECKING:
    from zitadel_auth.session.sources import ZitadelHostedSession, ZitadelStoredSession


@dataclass
class _Storage:
    stored: bool = False
    chunks: int = 0
    origin: str | None = None


@dataclass(frozen=True, kw_only=True)
class _Fields:
    id: str
    user_id: str
    tokens: ZitadelTokenSet
    created_at: float
    last_used: float
    server_session_id: str | None = None
    team: str | None = None
    auth_time: float | None = None
    acr: str | None = None
    amr: tuple[str, ...] = ()
    actor: str | None = None
    claims: Mapping[str, Any] | None = None
    identifier: str | None = None
    identifier_property: str | None = None
    display: str | None = None
    resource_tokens: Mapping[str, ZitadelTokenSet] | None = None
    requested_resources: Mapping[str, str | None] | None = None


class ZitadelUserSession:
    """The signed-in user. Times are unix seconds. ``replace`` gives a changed copy."""

    def __init__(
        self,
        *,
        clock: ZitadelClock = system_clock,
        unavailable: ZitadelAuthError | None = None,
        **fields: Any,
    ) -> None:
        if fields.get("amr") is not None:
            fields["amr"] = tuple(fields["amr"])
        else:
            fields.pop("amr", None)
        self._fields = _Fields(**fields)
        self._clock = clock
        self._unavailable = unavailable
        self.storage = _Storage()
        self.unsaved = False

    @property
    def id(self) -> str:
        return self._fields.id

    @property
    def user_id(self) -> str:
        return self._fields.user_id

    @property
    def server_session_id(self) -> str | None:
        return self._fields.server_session_id

    @property
    def team(self) -> str | None:
        return self._fields.team

    @property
    def auth_time(self) -> float | None:
        return self._fields.auth_time

    @property
    def acr(self) -> str | None:
        return self._fields.acr

    @property
    def amr(self) -> tuple[str, ...]:
        return self._fields.amr

    @property
    def actor(self) -> str | None:
        return self._fields.actor

    @property
    def claims(self) -> dict[str, Any]:
        return dict(self._fields.claims or {})

    @property
    def identifier(self) -> str | None:
        return self._fields.identifier

    @property
    def identifier_property(self) -> str | None:
        return self._fields.identifier_property

    @property
    def display(self) -> str | None:
        return self._fields.display

    @property
    def tokens(self) -> ZitadelTokenSet:
        return self._fields.tokens

    @property
    def created_at(self) -> float:
        return self._fields.created_at

    @property
    def last_used(self) -> float:
        return self._fields.last_used

    @property
    def resource_tokens(self) -> dict[str, ZitadelTokenSet]:
        return dict(self._fields.resource_tokens or {})

    @property
    def requested_resources(self) -> dict[str, str | None]:
        return dict(self._fields.requested_resources or {})

    def access_token(self) -> ZitadelAccessToken:
        return self._token(self._fields.tokens)

    def access_token_for(self, resource: str) -> ZitadelAccessToken:
        return self._token((self._fields.resource_tokens or {}).get(resource))

    def _token(self, tokens: ZitadelTokenSet | None) -> ZitadelAccessToken:
        if tokens is None:
            raise ZitadelAuthError("login_required")
        if tokens.expires_at is not None and tokens.expires_at <= self._clock.now():
            raise self._unavailable or ZitadelAuthError("try_again")
        return tokens.access_token

    def replace(
        self, *, unavailable: ZitadelAuthError | None = None, **changes: Any
    ) -> ZitadelUserSession:
        values = {**self._fields.__dict__, **changes}
        if unavailable is None and "tokens" not in changes:
            unavailable = self._unavailable
        other = ZitadelUserSession(clock=self._clock, unavailable=unavailable, **values)
        other.storage = self.storage
        other.unsaved = self.unsaved
        return other

    def principal(self, dialect: ZitadelDialect) -> ZitadelPrincipal:
        claims: dict[str, Any] = {
            **self.claims,
            "sub": self.user_id,
            "sid": self.server_session_id or self.id,
        }
        # The ID token does not name the granted scopes. The token set does.
        if "scope" not in claims and self.tokens.scopes:
            claims["scope"] = " ".join(s.value for s in self.tokens.scopes)
        if self.acr is not None:
            claims["acr"] = self.acr
        if self.amr:
            claims["amr"] = list(self.amr)
        if self.auth_time is not None:
            claims["auth_time"] = math.floor(self.auth_time)
        if self.actor is not None:
            claims["act"] = {"sub": self.actor}
        principal = dialect.principal(claims, self.tokens.access_token)
        return principal if self.team is None else principal.with_team(self.team)

    def to_dict(self) -> dict[str, Any]:
        return {"id": self.id, "userId": self.user_id, "team": self.team}

    def __repr__(self) -> str:
        return f"ZitadelUserSession({self.id!r})"


def _without_none(values: dict[str, Any]) -> dict[str, Any]:
    return {k: v for k, v in values.items() if v is not None}


def encode_session(session: ZitadelUserSession) -> str:
    """The stored form, the same in every Zitadel library."""
    requested, held = session.requested_resources, session.resource_tokens
    resources = {}
    for name in dict.fromkeys([*requested, *held]):
        wire = to_wire_tokens(held[name]) if name in held else {}
        if requested.get(name) is not None:
            wire["project"] = requested[name]
        resources[str(name)] = wire
    fields = session._fields
    return to_json(
        _without_none(
            {
                "id": session.id,
                "user_id": session.user_id,
                "server_session_id": session.server_session_id,
                "team": session.team,
                "auth_time": None if session.auth_time is None else math.floor(session.auth_time),
                "acr": session.acr,
                "amr": list(session.amr) or None,
                "actor": session.actor,
                "claims": dict(fields.claims or {}),
                "tokens": to_wire_tokens(session.tokens),
                "resources": resources or None,
                "created_at": math.floor(session.created_at),
                "last_used": math.floor(session.last_used),
            }
        )
    )


def decode_session(text: str, clock: ZitadelClock = system_clock) -> ZitadelUserSession | None:
    try:
        wire = parse_json(text)
        resources = wire.get("resources") or {}
        return ZitadelUserSession(
            clock=clock,
            id=wire["id"],
            user_id=wire["user_id"],
            server_session_id=wire.get("server_session_id"),
            team=wire.get("team"),
            auth_time=wire.get("auth_time") or None,
            acr=wire.get("acr"),
            amr=wire.get("amr"),
            actor=wire.get("actor"),
            claims=wire.get("claims"),
            tokens=from_wire_tokens(wire["tokens"]),
            resource_tokens={
                name: from_wire_tokens(one)
                for name, one in resources.items()
                if one.get("access_token") is not None
            },
            requested_resources={name: one.get("project") for name, one in resources.items()},
            created_at=float(wire["created_at"]),
            last_used=float(wire["last_used"]),
        )
    except (ValueError, KeyError, TypeError, AttributeError, ZitadelAuthError):
        return None


class ZitadelUserSessionSource(Protocol):
    """Where a session comes from. ``save`` and ``end`` return Set-Cookie values."""

    def load(self, request: Request) -> ZitadelUserSession | None: ...

    def save(self, session: ZitadelUserSession) -> Sequence[str]: ...

    def end(self, session: ZitadelUserSession) -> Sequence[str]: ...


@dataclass(frozen=True)
class ZitadelOpenedSession:
    session: ZitadelUserSession | None
    cookies: tuple[str, ...] = ()


LoginUrl = Callable[[str | None, str | None], str | None]


class ZitadelSessions:
    """Opens the session of a request and renews it when its token ends."""

    def __init__(
        self,
        *,
        source: ZitadelUserSessionSource,
        renewer: ZitadelTokenRenewer | None = None,
        clock: ZitadelClock = system_clock,
        login_url: LoginUrl | None = None,
        locker: ZitadelLocker | None = None,
        timeout: float = 10.0,
    ) -> None:
        self._source = source
        self._renewer = renewer
        self._clock = clock
        self._login_url: LoginUrl = login_url or (lambda team, origin: None)
        self._locker = locker or ZitadelMemoryLocker()
        self._lease = math.ceil(timeout) * 3

    @property
    def hosted(self) -> ZitadelHostedSession | None:
        from zitadel_auth.session.sources import ZitadelHostedSession

        return self._source if isinstance(self._source, ZitadelHostedSession) else None

    def open(self, request: Request) -> ZitadelOpenedSession:
        from zitadel_auth.session.sources import ZitadelStoredSession

        # The hosted session needs no renewal, and says what to do with its cookie.
        hosted = self.hosted
        if hosted is not None:
            return hosted.probe(request)
        session = self._source.load(request)
        if session is None:
            return ZitadelOpenedSession(None, tuple(self._lapsed(request)))
        tokens = session.tokens
        # Nothing can renew it, so the login ends with its token.
        if (
            tokens.refresh_token is None
            and tokens.expires_at is not None
            and tokens.expires_at <= self._clock.now()
        ):
            return ZitadelOpenedSession(None)
        if isinstance(self._source, ZitadelStoredSession) and self._renewable(session):
            return self._open_stored(self._source, session)
        return self._touch(session, self._renew(session))

    def load(self, request: Request) -> ZitadelUserSession | None:
        return self._source.load(request)

    def _lapsed(self, request: Request) -> list[str]:
        """The cookies that clear a session the source refused because it is past its life."""
        from zitadel_auth.session.sources import ZitadelCookieSession, ZitadelStoredSession

        if isinstance(self._source, (ZitadelCookieSession, ZitadelStoredSession)):
            return self._source.lapsed(request)
        return []

    def _open_stored(
        self, source: ZitadelStoredSession, session: ZitadelUserSession
    ) -> ZitadelOpenedSession:
        with self._locker.lock(
            f"zitadel:session:{session.id}", lease_seconds=self._lease, wait_seconds=self._lease
        ):
            current = source.read(session.id)
            if current is None:
                return ZitadelOpenedSession(None)
            return self._touch(current, self._renew(current))

    def _touch(
        self, session: ZitadelUserSession, updated: ZitadelUserSession
    ) -> ZitadelOpenedSession:
        # After a failed renewal the cookie is not written: another server can have
        # renewed it, and the stored tokens are not saved again.
        if updated.unsaved:
            return ZitadelOpenedSession(updated)
        stale = self._clock.now() - updated.last_used >= 60
        if updated is session and not stale:
            return ZitadelOpenedSession(session)
        used = updated.replace(last_used=self._clock.now())
        return ZitadelOpenedSession(used, tuple(self._source.save(used)))

    def _renewable(self, session: ZitadelUserSession) -> bool:
        tokens = session.tokens
        return (
            tokens.refresh_token is not None
            and tokens.expires_at is not None
            and tokens.expires_at - self._clock.now() <= 30
        )

    def save(self, session: ZitadelUserSession) -> Sequence[str]:
        return self._source.save(session)

    def end(self, session: ZitadelUserSession) -> Sequence[str]:
        return self._source.end(session)

    def switch_team(self, session: ZitadelUserSession, team: str) -> ZitadelUserSession:
        """The same session, or ``login_required`` with the address of a login for the team."""
        if session.team == team:
            return session
        raise ZitadelAuthError(
            "login_required", login_url=self._login_url(team, session.storage.origin)
        )

    def _renew(self, session: ZitadelUserSession) -> ZitadelUserSession:
        expires, refresh = session.tokens.expires_at, session.tokens.refresh_token
        now = self._clock.now()
        if self._renewer is None or expires is None or expires - now > 30:
            return session
        if refresh is None:
            if expires > now:
                return session
            url = self._login_url(session.team, None)
            return session.replace(unavailable=ZitadelAuthError("login_required", login_url=url))
        try:
            return session.replace(tokens=self._renewer.renew(session.tokens))
        except ZitadelAuthError as error:
            if error.code == "server_unavailable":
                kept = session.replace(unavailable=error)
                kept.unsaved = True
                return kept
            if error.code != "renewal_refused":
                raise
            return self._refused(session, expires, error)

    def _refused(
        self, session: ZitadelUserSession, expires: float, error: ZitadelAuthError
    ) -> ZitadelUserSession:
        from zitadel_auth.session.sources import ZitadelStoredSession

        if isinstance(self._source, ZitadelStoredSession):
            other = self._source.read(session.id)
            mine = session.tokens.refresh_token
            theirs = other.tokens.refresh_token if other else None
            if other is not None and theirs != mine:
                return other
            self._source.end(session)
            raise error
        # Another server can have renewed the same cookie, so the cookie is never deleted here.
        if self._clock.now() - expires >= 60:
            url = self._login_url(session.team, None)
            answer = ZitadelAuthError("login_required", login_url=url)
        else:
            answer = ZitadelAuthError("try_again")
        refused = session.replace(unavailable=answer)
        refused.unsaved = True
        return refused


__all__ = [
    "ZitadelOpenedSession",
    "ZitadelSessions",
    "ZitadelUserSession",
    "ZitadelUserSessionSource",
    "decode_session",
    "encode_session",
]
