"""Where a login may return to, and the cookie that holds the open attempts."""

from __future__ import annotations

import re
from collections.abc import Mapping, Sequence
from dataclasses import dataclass
from typing import Any
from urllib.parse import parse_qsl, urlencode, urljoin, urlsplit

from zitadel_auth.authorize.authorize import (
    ZitadelAssurance,
    assurance_from_wire,
    assurance_to_wire,
)
from zitadel_auth.config.config import DEFAULT_LOGIN_PATH, ZitadelSignInOptions
from zitadel_auth.credential.sealer import ZitadelSealer
from zitadel_auth.internal.text import normal_path, normal_query, origin, parse_json, to_json
from zitadel_auth.port.port import ZitadelClock, system_clock
from zitadel_auth.port.web import Request
from zitadel_auth.session.sources import cookie_name, read_cookies, set_cookie

_ATTEMPT_NAME = "zitadel-attempt"
ATTEMPT_SECONDS = 600
_MAX_ATTEMPTS = 5


class ZitadelPrompt:
    NONE = "none"
    LOGIN = "login"
    CONSENT = "consent"
    SELECT_ACCOUNT = "select_account"
    CREATE = "create"


@dataclass(frozen=True)
class ZitadelRedirect:
    """Where to send the browser, with the cookies to set."""

    location: str
    cookies: tuple[str, ...] = ()
    kind: str = "redirect"


def _decode_component(value: str) -> str:
    if re.search(r"%(?![0-9A-Fa-f]{2})", value):
        raise ValueError("bad escape")
    out = bytearray()
    for index, part in enumerate(value.split("%")):
        if index:
            out.append(int(part[:2], 16))
            part = part[2:]
        out += part.encode()
    return out.decode("utf-8")


class ZitadelReturnTo:
    @staticmethod
    def resolve(value: str | None, redirect_url: str, fallback: str) -> str:
        """The path of ``value`` when it stays on this site, else ``fallback``."""
        if not value or value != value.strip() or re.search(r"[\x00-\x1f\x7f\\]", value):
            return fallback
        # Only a path, or a full address with a scheme: "orders" is neither.
        if not value.startswith("/") and not re.match(r"https?://", value, re.I):
            return fallback
        try:
            url = urlsplit(urljoin(redirect_url, value) if value.startswith("/") else value)
            if (
                not url.hostname
                or url.username
                or url.password
                or " " in url.netloc
                or "%" in url.netloc
                or origin(url.geturl()) != origin(redirect_url)
            ):
                return fallback
            path = normal_path(url.path)
            decoded = _decode_component(path)
        except ValueError:
            return fallback
        if decoded.startswith(("//", "/\\")):
            return fallback
        query = f"?{normal_query(url.query)}" if url.query else ""
        fragment = f"#{normal_query(url.fragment)}" if url.fragment else ""
        return f"{path}{query}{fragment}"


@dataclass(frozen=True, kw_only=True)
class ZitadelLoginAttempt:
    state: str
    nonce: str
    verifier: str
    return_to: str
    created_at: int
    team: str | None = None
    assurance: ZitadelAssurance | None = None
    resources: tuple[str, ...] | None = None
    scopes: tuple[str, ...] | None = None
    projects: Mapping[str, str] | None = None

    def __repr__(self) -> str:
        return "ZitadelLoginAttempt([redacted])"

    def to_wire(self) -> dict[str, Any]:
        wire: dict[str, Any] = {
            "state": self.state,
            "nonce": self.nonce,
            "verifier": self.verifier,
            "return_to": self.return_to,
            "created_at": self.created_at,
            "team": self.team,
            "assurance": assurance_to_wire(self.assurance),
            "resources": None if self.resources is None else list(self.resources),
            "scopes": None if self.scopes is None else list(self.scopes),
            "projects": None if self.projects is None else dict(self.projects),
        }
        return {k: v for k, v in wire.items() if v is not None}

    @classmethod
    def from_wire(cls, wire: Mapping[str, Any]) -> ZitadelLoginAttempt:
        resources, scopes = wire.get("resources"), wire.get("scopes")
        return cls(
            state=wire["state"],
            nonce=wire["nonce"],
            verifier=wire["verifier"],
            return_to=wire.get("return_to", ""),
            created_at=wire["created_at"],
            team=wire.get("team"),
            assurance=assurance_from_wire(wire.get("assurance")),
            resources=None if resources is None else tuple(resources),
            scopes=None if scopes is None else tuple(scopes),
            projects=wire.get("projects"),
        )


class ZitadelAttemptCookie:
    def __init__(
        self, sealer: ZitadelSealer, clock: ZitadelClock = system_clock, secure: bool = True
    ) -> None:
        self._sealer = sealer
        self._clock = clock
        self._secure = secure

    def read(self, request: Request) -> list[ZitadelLoginAttempt]:
        value = read_cookies(request).get(cookie_name(_ATTEMPT_NAME, self._secure))
        plain = None if value is None else self._sealer.open("attempt", value)
        if plain is None:
            return []
        now = self._clock.now()
        return [
            ZitadelLoginAttempt.from_wire(one)
            for one in parse_json(plain)
            if now < one["created_at"] + ATTEMPT_SECONDS
        ]

    def write(self, attempts: Sequence[ZitadelLoginAttempt]) -> str:
        name = cookie_name(_ATTEMPT_NAME, self._secure)
        # The oldest attempts are dropped until the cookie fits the browser limit.
        kept = list(attempts)[-_MAX_ATTEMPTS:]
        while kept:
            text = to_json([one.to_wire() for one in kept])
            value = self._sealer.seal("attempt", text)
            if len(value) <= 4000:
                return set_cookie(name, value, ATTEMPT_SECONDS, self._secure)
            kept = kept[1:]
        return set_cookie(name, "", 0, self._secure)


def login_page_url(
    login_path: str, request_url: str, options: ZitadelSignInOptions | None = None
) -> str:
    """The hosted login page with ``next`` set to the page of the request."""
    options = options or ZitadelSignInOptions()
    if login_path.startswith("/") and not login_path.startswith("//"):
        page = urlsplit("http://app.invalid" + login_path)
    else:
        page = urlsplit("http://app.invalid" + DEFAULT_LOGIN_PATH)
    request = urlsplit(request_url)
    kept = [
        pair
        for pair in request.query.split("&")
        if pair and "next" not in dict(parse_qsl(pair, keep_blank_values=True))
    ]
    # The slashes are collapsed, so that `next` is never read as another host.
    path = "/" + normal_path(request.path).lstrip("/")
    values = [
        (k, v) for k, v in parse_qsl(page.query, keep_blank_values=True) if k != "next"
    ]
    values.append(("next", f"{path}?{'&'.join(kept)}" if kept else path))
    for name, value in (
        ("account_name", options.account_name),
        ("flow_purpose", options.flow_purpose),
        ("team_id", options.team_id),
    ):
        if value:
            values = [(k, v) for k, v in values if k != name] + [(name, value)]
    values.sort(key=lambda pair: pair[0])
    fragment = f"#{page.fragment}" if page.fragment else ""
    return f"{normal_path(page.path)}?{urlencode(values, safe='*')}{fragment}"


def pending_sign_in(query: Mapping[str, Sequence[str]]) -> bool:
    purpose = next(iter(query.get("flow_purpose", [])), "")
    return (
        purpose in ("profiling", "reauth", "link_account")
        or "auth_request" in query
        or "flow" in query
    )
