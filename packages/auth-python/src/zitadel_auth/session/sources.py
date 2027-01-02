"""Sessions in the cookie, in a store, or held by ZITADEL (the hosted mode)."""

from __future__ import annotations

import contextlib
import hashlib
import math
import re
import threading
from collections.abc import Callable, Mapping, Sequence
from dataclasses import dataclass, replace
from datetime import datetime
from typing import Any, Protocol, TypeVar
from urllib.parse import quote, urlencode, urlsplit

from zitadel_auth.config.config import ZitadelLifetime
from zitadel_auth.credential.sealer import ZitadelSealer
from zitadel_auth.credential.token import ZitadelAccessToken, ZitadelSecret
from zitadel_auth.failure.failure import ZitadelAuthError, config_invalid
from zitadel_auth.grant.grant import ZitadelTokenSet
from zitadel_auth.internal.text import LOOPBACK, from_b64url, origin, parse_json
from zitadel_auth.port.port import ZitadelClock, system_clock
from zitadel_auth.port.transport import Headers, Request, Response, Transport
from zitadel_auth.session.me import Query, ZitadelMe
from zitadel_auth.session.session import (
    ZitadelOpenedSession,
    ZitadelUserSession,
    decode_session,
    encode_session,
)

T = TypeVar("T")
_SESSION_NAME = "zitadel-session"
_CHUNK = 4000
_MAX_CHUNKS = 9
_SERVER_COOKIE = "zitadel_session"
# The answers of another project are remembered, so that the server is asked once for them.
_FOREIGN_SECONDS = 5 * 60
_FOREIGN_MAX = 1024
_MEMORY_MAX_RECORDS = 100_000
_MEMORY_MAX_PER_USER = 100


def read_cookies(request: Request) -> dict[str, str]:
    found: dict[str, str] = {}
    for part in (request.headers.get("cookie") or "").split(";"):
        name, equals, value = part.partition("=")
        name = name.strip()
        if equals and name and name not in found:
            found[name] = value.strip()
    return found


def cookie_name(name: str, secure: bool) -> str:
    return f"__Host-{name}" if secure else name


def set_cookie(name: str, value: str, max_age: int | None, secure: bool) -> str:
    age = "" if max_age is None else f"; Max-Age={max_age}"
    tail = "; Secure" if secure else ""
    return f"{name}={value}; Path=/{age}; HttpOnly; SameSite=Lax{tail}"


def with_cookies(response: Response, cookies: Sequence[str]) -> Response:
    if not cookies:
        return response
    headers = response.headers.copy()
    for cookie in cookies:
        headers.add("set-cookie", cookie)
    return replace(response, headers=headers)


def _ended(session: ZitadelUserSession, lifetime: ZitadelLifetime, now: float) -> bool:
    return (
        now >= session.created_at + lifetime.max_seconds
        or now >= session.last_used + lifetime.idle_seconds
    )


def _remaining(session: ZitadelUserSession, lifetime: ZitadelLifetime, now: float) -> int:
    return max(1, math.floor(session.created_at - now) + lifetime.max_seconds)


class ZitadelCookieSession:
    """The whole session, sealed, in the cookie (in parts when it is large)."""

    def __init__(
        self,
        *,
        sealer: ZitadelSealer,
        lifetime: ZitadelLifetime,
        clock: ZitadelClock = system_clock,
        secure: bool = True,
    ) -> None:
        self._sealer = sealer
        self._lifetime = lifetime
        self._clock = clock
        self._secure = secure

    def load(self, request: Request) -> ZitadelUserSession | None:
        found = self._sealed(request)
        if found is None:
            return None
        session = decode_session(found[0], self._clock)
        if session is None or _ended(session, self._lifetime, self._clock.now()):
            return None
        session.storage.chunks, session.storage.stored = found[1], True
        return session

    def lapsed(self, request: Request) -> list[str]:
        """The cookies that clear a session which the request holds, sealed by this library, but
        which is past its idle or maximum life. Empty for any other request."""
        found = self._sealed(request)
        if found is None:
            return []
        session = decode_session(found[0], self._clock)
        if session is not None and not _ended(session, self._lifetime, self._clock.now()):
            return []
        return self._cleared()

    def _sealed(self, request: Request) -> tuple[str, int] | None:
        """The plain session and the number of chunks that hold it, or None."""
        cookies = read_cookies(request)
        name = cookie_name(_SESSION_NAME, self._secure)
        value = cookies.get(name, "")
        chunks = 0
        if not value:
            for index in range(1, _MAX_CHUNKS + 1):
                part = cookies.get(f"{name}.{index}")
                if part is None:
                    break
                value += part
                chunks = index
        plain = self._sealer.open("session", value) if value else None
        return None if plain is None else (plain, chunks)

    def save(self, session: ZitadelUserSession) -> list[str]:
        value = self._sealer.seal("session", encode_session(session))
        if len(value) > _CHUNK * _MAX_CHUNKS:
            raise ZitadelAuthError("session_too_large")
        name = cookie_name(_SESSION_NAME, self._secure)
        age = _remaining(session, self._lifetime, self._clock.now())
        old = session.storage.chunks
        out: list[str] = []
        used = 0
        if len(value) <= _CHUNK:
            out.append(set_cookie(name, value, age, self._secure))
        else:
            while used * _CHUNK < len(value):
                part = value[used * _CHUNK : (used + 1) * _CHUNK]
                out.append(set_cookie(f"{name}.{used + 1}", part, age, self._secure))
                used += 1
            out.append(set_cookie(name, "", 0, self._secure))
        # A new login cannot know what an earlier one left in the browser, so it clears all.
        last = old if session.storage.stored else _MAX_CHUNKS
        for index in range(used + 1, last + 1):
            out.append(set_cookie(f"{name}.{index}", "", 0, self._secure))
        session.storage.chunks = used
        return out

    def end(self, session: ZitadelUserSession) -> list[str]:
        return self._cleared()

    def _cleared(self) -> list[str]:
        name = cookie_name(_SESSION_NAME, self._secure)
        out = [set_cookie(name, "", 0, self._secure)]
        # Every part, so that a part of an earlier login cannot come back.
        out += [set_cookie(f"{name}.{i}", "", 0, self._secure) for i in range(1, _MAX_CHUNKS + 1)]
        return out


@dataclass(frozen=True)
class ZitadelUserSessionRecord:
    id: str
    user_id: str
    data: str
    expires_at: float
    server_session_id: str | None = None


class ZitadelUserSessionStore(Protocol):
    def create(self, record: ZitadelUserSessionRecord) -> None: ...

    def read(self, id: str) -> ZitadelUserSessionRecord | None: ...

    def update_if_present(self, record: ZitadelUserSessionRecord) -> bool: ...

    def delete(self, id: str) -> None: ...


class ZitadelSessionIndex(Protocol):
    def delete_by_user(self, user_id: str) -> None: ...

    def delete_by_server_session(self, server_session_id: str) -> None: ...


class ZitadelMemoryStore:
    """A store of one process, with the index for back-channel logout.

    It keeps at most 100 records per user and 100000 in total. When a limit is reached, the
    oldest record is dropped.
    """

    def __init__(self) -> None:
        self._records: dict[str, ZitadelUserSessionRecord] = {}
        self._by_user: dict[str, dict[str, None]] = {}
        self._lock = threading.Lock()

    def create(self, record: ZitadelUserSessionRecord) -> None:
        with self._lock:
            self._remove(record.id)
            owned = self._by_user.get(record.user_id, {})
            if len(owned) >= _MEMORY_MAX_PER_USER:
                self._remove(next(iter(owned)))
            if len(self._records) >= _MEMORY_MAX_RECORDS:
                self._remove(next(iter(self._records)))
            self._records[record.id] = record
            self._link(record)

    def read(self, id: str) -> ZitadelUserSessionRecord | None:
        with self._lock:
            return self._records.get(id)

    def update_if_present(self, record: ZitadelUserSessionRecord) -> bool:
        with self._lock:
            old = self._records.get(record.id)
            if old is None:
                return False
            if old.user_id != record.user_id:
                self._unlink(old)
                self._link(record)
            self._records[record.id] = record
            return True

    def delete(self, id: str) -> None:
        with self._lock:
            self._remove(id)

    def delete_by_user(self, user_id: str) -> None:
        self._delete_where(lambda r: r.user_id == user_id)

    def delete_by_server_session(self, server_session_id: str) -> None:
        self._delete_where(lambda r: r.server_session_id == server_session_id)

    def _delete_where(self, matches: Callable[[ZitadelUserSessionRecord], bool]) -> None:
        with self._lock:
            for key in [k for k, r in self._records.items() if matches(r)]:
                self._remove(key)

    def _link(self, record: ZitadelUserSessionRecord) -> None:
        self._by_user.setdefault(record.user_id, {})[record.id] = None

    def _remove(self, id: str) -> None:
        record = self._records.pop(id, None)
        if record is not None:
            self._unlink(record)

    def _unlink(self, record: ZitadelUserSessionRecord) -> None:
        owned = self._by_user[record.user_id]
        del owned[record.id]
        if not owned:
            del self._by_user[record.user_id]


def _stored(work: Callable[[], T]) -> T:
    try:
        return work()
    except ZitadelAuthError:
        raise
    except Exception as cause:
        raise ZitadelAuthError("store_unavailable", cause=cause) from cause


class ZitadelStoredSession:
    """The session in a store of the application; the cookie holds only its sealed ID."""

    def __init__(
        self,
        *,
        sealer: ZitadelSealer,
        lifetime: ZitadelLifetime,
        store: ZitadelUserSessionStore,
        clock: ZitadelClock = system_clock,
        secure: bool = True,
    ) -> None:
        self._store = store
        self._sealer = sealer
        self._lifetime = lifetime
        self._clock = clock
        self._secure = secure

    @property
    def index(self) -> ZitadelSessionIndex | None:
        store: Any = self._store
        if callable(getattr(store, "delete_by_user", None)) and callable(
            getattr(store, "delete_by_server_session", None)
        ):
            return store  # type: ignore[no-any-return]
        return None

    def load(self, request: Request) -> ZitadelUserSession | None:
        value = read_cookies(request).get(cookie_name(_SESSION_NAME, self._secure))
        id = None if value is None else self._sealer.open("session-id", value)
        return None if id is None else self.read(id)

    def read(self, id: str) -> ZitadelUserSession | None:
        record = _stored(lambda: self._store.read(id))
        plain = None if record is None else self._sealer.open("session", record.data)
        session = None if plain is None else decode_session(plain, self._clock)
        # The record must belong to the ID, so that a store mix-up ends the session.
        if (
            session is None
            or session.id != id
            or _ended(session, self._lifetime, self._clock.now())
        ):
            return None
        session.storage.stored = True
        return session

    def save(self, session: ZitadelUserSession) -> list[str]:
        record = ZitadelUserSessionRecord(
            id=session.id,
            user_id=session.user_id,
            server_session_id=session.server_session_id,
            data=self._sealer.seal("session", encode_session(session)),
            expires_at=session.created_at + self._lifetime.max_seconds,
        )
        if session.storage.stored:
            if not _stored(lambda: self._store.update_if_present(record)):
                raise ZitadelAuthError("login_required")
        else:
            _stored(lambda: self._store.create(record))
            session.storage.stored = True
        value = self._sealer.seal("session-id", session.id)
        age = _remaining(session, self._lifetime, self._clock.now())
        return [set_cookie(cookie_name(_SESSION_NAME, self._secure), value, age, self._secure)]

    def end(self, session: ZitadelUserSession) -> list[str]:
        _stored(lambda: self._store.delete(session.id))
        return self._cleared()

    def lapsed(self, request: Request) -> list[str]:
        """The cookie that clears a session which the cookie holds, sealed by this library, but
        which the store no longer holds or holds past its life. The record is deleted too. Empty
        otherwise."""
        value = read_cookies(request).get(cookie_name(_SESSION_NAME, self._secure))
        session_id = None if value is None else self._sealer.open("session-id", value)
        if not session_id or self.read(session_id) is not None:
            return []
        _stored(lambda: self._store.delete(session_id))
        return self._cleared()

    def _cleared(self) -> list[str]:
        return [set_cookie(cookie_name(_SESSION_NAME, self._secure), "", 0, self._secure)]


class _Foreign:
    def __init__(self) -> None:
        self._until: dict[bytes, float] = {}
        self._lock = threading.Lock()

    def knows(self, token: str, now: float) -> bool:
        with self._lock:
            return now < self._until.get(_digest(token), 0)

    def remember(self, token: str, now: float) -> None:
        key = _digest(token)
        with self._lock:
            for other, until in list(self._until.items()):
                if len(self._until) < _FOREIGN_MAX and now < until:
                    break
                del self._until[other]
            self._until[key] = now + _FOREIGN_SECONDS


def _digest(value: str) -> bytes:
    return hashlib.sha256(value.encode("utf-8", "surrogatepass")).digest()


def _escape_name(value: str) -> str:
    # Every byte outside A-Za-z0-9_- is percent-encoded.
    out = ""
    for byte in value.encode():
        one = chr(byte)
        out += one if re.fullmatch(r"[A-Za-z0-9_-]", one) else f"%{byte:02X}"
    return out


def _loopback(address: str) -> bool:
    name = urlsplit(address).hostname or ""
    return name in LOOPBACK


def _first(headers: Headers, name: str) -> str:
    return (headers.get(name) or "").split(",", 1)[0].strip()


def _object(body: bytes | str) -> dict[str, Any] | None:
    try:
        value = parse_json(body)
    except ValueError:
        return None
    return value if isinstance(value, dict) else None


def _text(value: Any) -> str | None:
    return value if isinstance(value, str) and value else None


def _expiry(me: Mapping[str, Any]) -> float | None:
    value = me.get("expires_at")
    if not isinstance(value, str):
        return None
    try:
        return datetime.fromisoformat(value.replace("Z", "+00:00")).timestamp()
    except ValueError:
        return None


def _is_jwt(token: str) -> bool:
    parts = token.split(".")
    if len(parts) < 3:
        return False
    try:
        header = _object(from_b64url(parts[0].rstrip("=")))
    except ValueError:
        return False
    return header is not None and _text(header.get("alg")) is not None


def _json(answer: Response) -> Any:
    if not 200 <= answer.status <= 299:
        down = answer.status >= 500 or answer.status == 429
        raise ZitadelAuthError("server_unavailable" if down else "server_refused")
    try:
        return parse_json(answer.body)
    except ValueError:
        raise ZitadelAuthError("server_refused") from None


class ZitadelHostedSession:
    """ZITADEL holds the session; the application asks it with the cookie of the browser."""

    def __init__(
        self,
        *,
        project_id: str,
        project_secret: ZitadelSecret,
        transport: Transport,
        clock: ZitadelClock = system_clock,
        per_request_origin: bool = False,
        trust_forwarded_headers: bool = False,
        timeout: float = 5.0,
    ) -> None:
        for name, value in (
            ("projectId", project_id),
            ("projectSecret", project_secret),
            ("fetch", transport),
        ):
            if not value:
                raise config_invalid(name)
        self.project_id = str(project_id)
        self.project_secret = project_secret
        self.transport = transport
        self.timeout = timeout
        self.trusts_forwarded_headers = trust_forwarded_headers
        self._per_request = per_request_origin
        self._clock = clock
        self._foreign = _Foreign()
        self._server: str | None = None
        self._insecure = False

    def for_server(
        self,
        server: str,
        insecure: bool,
        *,
        transport: Transport | None = None,
        clock: ZitadelClock | None = None,
        per_request_origin: bool | None = None,
        trust_forwarded_headers: bool | None = None,
        timeout: float | None = None,
    ) -> ZitadelHostedSession:
        other = ZitadelHostedSession(
            project_id=self.project_id,
            project_secret=self.project_secret,
            transport=transport or self.transport,
            clock=clock or self._clock,
            per_request_origin=self._per_request
            if per_request_origin is None
            else per_request_origin,
            trust_forwarded_headers=self.trusts_forwarded_headers
            if trust_forwarded_headers is None
            else trust_forwarded_headers,
            timeout=timeout or self.timeout,
        )
        other._server, other._insecure, other._foreign = server, insecure, self._foreign
        return other

    def origin(self, request: Request) -> str:
        parts = urlsplit(request.url)
        protocol, host = parts.scheme, parts.netloc.rsplit("@", 1)[-1]
        if self.trusts_forwarded_headers:
            protocol = _first(request.headers, "x-forwarded-proto").lower() or protocol
            host = _first(request.headers, "x-forwarded-host") or host
        scheme = "http" if protocol == "http" else "https"
        try:
            if re.search(r"[\s/\\?#@]", host) or not urlsplit(f"{scheme}://{host}").hostname:
                raise ValueError
            return origin(f"{scheme}://{host}")
        except ValueError:
            return origin(request.url)

    def cookies(self, request: Request | None = None) -> tuple[str, str]:
        """The names of the own cookie of the application and of the shared one."""
        shared = cookie_name(_SERVER_COOKIE, self._secure(request))
        return f"{shared}_{_escape_name(self.project_id)}", shared

    @property
    def cookie_name(self) -> str:
        return self.cookies()[0]

    def cookie(
        self, request: Request | None, name: str, value: str, max_age: int | None = None
    ) -> str:
        return set_cookie(name, value, max_age, self._secure(request))

    def _secure(self, request: Request | None) -> bool:
        # False only over plain http on a loopback address.
        if not self._per_request or request is None:
            return not self._insecure
        address = self.origin(request)
        return not (address.startswith("http:") and _loopback(address))

    def probe(self, request: Request) -> ZitadelOpenedSession:
        none = ZitadelOpenedSession(None)
        jar = read_cookies(request)
        own, shared = self.cookies(request)
        name = own if jar.get(own) else shared
        value = jar.get(name)
        if not value or self._foreign.knows(value, self._clock.now()):
            return none
        token = ZitadelAccessToken(value)
        answer = self._call("GET", "sessions/me", value)
        kind, me = self._judge(value, answer)
        if kind == "undecided":
            raise ZitadelAuthError("server_unavailable")
        if kind == "refused":
            return ZitadelOpenedSession(None, (self.cookie(request, name, "", 0),))
        if kind != "live":
            return none
        now = self._clock.now()
        id = str(me.get("session_id") or "")
        user = me.get("user")
        user = user if isinstance(user, dict) else {}
        session = ZitadelUserSession(
            clock=self._clock,
            id=id,
            user_id=me["user_id"],
            server_session_id=id,
            identifier=_text(user.get("identifier")),
            identifier_property=_text(user.get("identifier_property")),
            display=_text(user.get("display")),
            tokens=ZitadelTokenSet(access_token=token, expires_at=_expiry(me)),
            created_at=now,
            last_used=now,
        )
        session.storage.origin = self.origin(request)
        cookies = (self.cookie(request, own, value, self._lifetime(me)),) if name == shared else ()
        return ZitadelOpenedSession(session, cookies)

    def load(self, request: Request) -> ZitadelUserSession | None:
        return self.probe(request).session

    def copy(self, request: Request, token: str, status: int, body: bytes) -> str | None:
        """The own cookie for a live shared session, after a proxied probe."""
        kind, me = self._judge(token, Response(status, Headers(), body))
        if kind != "live":
            return None
        return self.cookie(request, self.cookies(request)[0], token, self._lifetime(me))

    def retire(self, token: str, sign_out: bool) -> bool:
        """True when the shared cookie can be cleared: it is dead or of this project."""
        if _is_jwt(token):
            return False
        try:
            answer = self._call("GET", "sessions/me", token)
        except ZitadelAuthError:
            return False
        if answer.status == 401:
            return True
        body = _object(answer.body) or {}
        if answer.status in (404, 403):
            return body.get("code") == "sess.not_found"
        if answer.status != 200 or body.get("project_id") != self.project_id:
            return False
        if sign_out:
            # The browser drops the cookie also when the server does not answer.
            with contextlib.suppress(ZitadelAuthError):
                self._revoke(token)
        return True

    def sign_out(self, request: Request) -> list[str]:
        jar = read_cookies(request)
        own, shared = self.cookies(request)
        out: list[str] = []
        mine = jar.get(own)
        if mine:
            with contextlib.suppress(ZitadelAuthError):
                self._revoke(mine)
            out.append(self.cookie(request, own, "", 0))
        theirs = jar.get(shared)
        if theirs and self.retire(theirs, True):
            out.append(self.cookie(request, shared, "", 0))
        return out

    def save(self, session: ZitadelUserSession) -> list[str]:
        return []

    def end(self, session: ZitadelUserSession) -> list[str]:
        self._revoke(session.tokens.access_token.reveal())
        return [self.cookie(None, self.cookie_name, "", 0)]

    def me(self, session: ZitadelUserSession | None) -> ZitadelMe | None:
        if session is None:
            return None
        token = session.tokens.access_token.reveal()
        return ZitadelMe(lambda path, in_project, query: self._read(token, path, in_project, query))

    def _read(self, token: str, path: str, in_project: bool, query: Query) -> Any:
        values = dict(query or {})
        base = "api/v1/platform"
        if in_project:
            project = values.pop("project_id", "") or self.project_id
            base = f"api/v1/projects/{quote(project, safe=_URI_SAFE)}"
        search = f"?{urlencode(values)}" if values else ""
        return _json(self._send("GET", f"{base}/{path}{search}", token, {}))

    def _lifetime(self, me: Mapping[str, Any]) -> int | None:
        end = _expiry(me)
        return None if end is None else max(1, math.floor(end - self._clock.now()))

    def _judge(self, token: str, answer: Response) -> tuple[str, dict[str, Any]]:
        body = _object(answer.body)
        code = (body or {}).get("code")
        if answer.status == 401 or (answer.status == 404 and code == "sess.not_found"):
            return "refused", {}
        foreign = answer.status == 403 and code == "sess.project_mismatch"
        if not foreign and (answer.status != 200 or body is None):
            return "undecided", {}
        me = body or {}
        if foreign or me.get("project_id") != self.project_id:
            self._foreign.remember(token, self._clock.now())
            return "anonymous", {}
        end = _expiry(me)
        user = _text(me.get("user_id"))
        if user is None or (end is not None and not self._clock.now() < end):
            return "anonymous", {}
        return "live", me

    def _revoke(self, token: str) -> None:
        # A sign-out needs the CSRF token.
        csrf = self._call("GET", "sessions/me/csrf", token)
        if csrf.status == 401:
            return
        body = _json(csrf)
        proof = body.get("csrf_token") if isinstance(body, dict) else None
        headers = {"x-zitadel-csrf": str(proof)}
        ended = self._call("DELETE", "sessions/me", token, headers)
        if ended.status >= 300 and ended.status not in (401, 404):
            raise ZitadelAuthError("server_refused")

    def _call(
        self, method: str, path: str, token: str, headers: Mapping[str, str] | None = None
    ) -> Response:
        project = quote(self.project_id, safe=_URI_SAFE)
        return self._send(method, f"api/v1/projects/{project}/{path}", token, headers or {})

    def _send(self, method: str, path: str, token: str, headers: Mapping[str, str]) -> Response:
        if self._server is None:
            raise config_invalid("server")
        try:
            outgoing = Headers(headers)
            outgoing.set("cookie", f"__Host-{_SERVER_COOKIE}={token}")
            url = f"{self._server.removesuffix('/')}/{path}"
            return self.transport(Request(url, method, outgoing), self.timeout)
        except (OSError, ValueError) as cause:
            raise ZitadelAuthError("server_unavailable", cause=cause) from cause


# The characters that encodeURIComponent keeps.
_URI_SAFE = "-_.!~*'()"
