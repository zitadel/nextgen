"""A fake user, clock, random source and transport."""

from __future__ import annotations

from collections.abc import Sequence
from dataclasses import dataclass, replace
from typing import Any
from urllib.parse import urljoin

from zitadel_auth.config.config import ZitadelLifetime
from zitadel_auth.credential.sealer import ZitadelSealer
from zitadel_auth.credential.token import ZitadelAccessToken, ZitadelSecret
from zitadel_auth.grant.grant import ZitadelTokenSet
from zitadel_auth.identifier.identifier import ZitadelRole, ZitadelScope
from zitadel_auth.port.port import ZitadelClock, system_clock
from zitadel_auth.port.transport import Headers, Request, Response, Transport, urllib_transport
from zitadel_auth.session.session import ZitadelUserSession
from zitadel_auth.session.sources import ZitadelCookieSession

TEST_SECRET = "0123456789abcdef0123456789abcdef"
_EPOCH = 1_767_225_600  # 2026-01-01T00:00:00Z


class ZitadelFixedClock:
    """A clock that moves only on ``advance``."""

    def __init__(self, start: float = _EPOCH) -> None:
        self._time = float(start)

    def now(self) -> float:
        return self._time

    def advance(self, seconds: float) -> None:
        self._time += seconds


class ZitadelFixedRandom:
    """Repeats the given bytes. Use it as ``random``."""

    def __init__(self, data: bytes) -> None:
        self._data = data

    def __call__(self, size: int) -> bytes:
        return bytes(self._data[i % len(self._data)] for i in range(size))


class ZitadelScriptedTransport:
    """Records the calls, and fails as often as asked."""

    def __init__(self, send: Transport = urllib_transport) -> None:
        self.calls: list[Request] = []
        self._send = send
        self._failures = 0

    def fail_next(self, count: int) -> None:
        self._failures = count

    def __call__(self, request: Request, timeout: float) -> Response:
        self.calls.append(request)
        if self._failures > 0:
            self._failures -= 1
            raise OSError("scripted network failure")
        return self._send(request, timeout)


def fake_user(clock: ZitadelClock | None = None, **fields: Any) -> ZitadelUserSession:
    """A session of a signed-in user."""
    clock = clock or system_clock
    now = clock.now()
    values: dict[str, Any] = {
        "id": "session-1",
        "user_id": "user-1",
        "tokens": ZitadelTokenSet(
            access_token=ZitadelAccessToken("fake-access-token"), expires_at=now + 3600
        ),
        "created_at": now,
        "last_used": now,
        **fields,
    }
    return ZitadelUserSession(clock=clock, **values)


@dataclass(frozen=True)
class ZitadelFakeUser:
    name: str
    roles: Sequence[ZitadelRole] = ()
    scopes: Sequence[ZitadelScope] = ()
    team: str | None = None
    service: bool = False
    mfa: bool = False

    @classmethod
    def named(cls, name: str) -> ZitadelFakeUser:
        return cls(name)

    def with_role(self, role: ZitadelRole) -> ZitadelFakeUser:
        return replace(self, roles=(*self.roles, role))

    def in_team(self, team: str) -> ZitadelFakeUser:
        return replace(self, team=team)

    def with_scope(self, scope: ZitadelScope) -> ZitadelFakeUser:
        return replace(self, scopes=(*self.scopes, scope))

    def with_mfa(self) -> ZitadelFakeUser:
        return replace(self, mfa=True)

    def as_service(self) -> ZitadelFakeUser:
        return replace(self, service=True)

    def claims(self) -> dict[str, Any]:
        team = self.team or "team-1"
        claims: dict[str, Any] = {"sub": self.name}
        if self.service:
            claims["client_id"] = self.name
        else:
            claims.update(auth_time=_EPOCH, sid=f"session-of-{self.name}")
        if self.mfa:
            claims["amr"] = ["mfa"]
        if self.scopes:
            claims["scope"] = " ".join(str(s) for s in self.scopes)
        claims["urn:zitadel:iam:user:resourceowner:id"] = team
        claims["team_id"] = team
        claims["roles"] = [str(role) for role in self.roles]
        claims["urn:zitadel:iam:org:project:roles"] = {
            str(role): {team: "example.com"} for role in self.roles
        }
        return claims

    def request(self, method: str, path: str, clock: ZitadelClock | None = None) -> Request:
        """A request with the session cookie of this user."""
        clock = clock or ZitadelFixedClock()
        source = ZitadelCookieSession(
            sealer=ZitadelSealer([ZitadelSecret(TEST_SECRET)]),
            lifetime=ZitadelLifetime(3600, 86_400),
            clock=clock,
        )
        cookies = source.save(
            fake_user(
                clock,
                user_id=self.name,
                team=self.team or "team-1",
                claims=self.claims(),
            )
        )
        cookie = "; ".join(one.split(";")[0] for one in cookies)
        return Request(
            urljoin("https://app.example.com", path), method, Headers({"cookie": cookie})
        )
