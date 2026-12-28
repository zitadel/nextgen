"""The access rules that an MCP tool, prompt or resource declares in ``_meta``."""

from __future__ import annotations

from collections.abc import Callable, Mapping, Sequence
from dataclasses import dataclass
from typing import Any

from zitadel_auth.failure.failure import config_invalid
from zitadel_auth.identifier.identifier import ZitadelRole, ZitadelScope
from zitadel_auth.policy.coaz import COAZ_KEY, check_coaz

ACCESS_KEY = "com.zitadel/access"


@dataclass(frozen=True)
class ZitadelLoginRule:
    mfa: bool | None = None
    max_age_seconds: int | None = None
    acr: tuple[str, ...] | None = None


@dataclass(frozen=True)
class ZitadelTeamRule:
    required: bool | None = None
    argument: str | None = None


ZitadelProof = str


@dataclass(frozen=True, kw_only=True)
class ZitadelPolicy:
    public: bool | None = None
    scopes: tuple[str, ...] | None = None
    roles: tuple[str, ...] | None = None
    callers: tuple[str, ...] | None = None
    team: ZitadelTeamRule | None = None
    login: ZitadelLoginRule | None = None
    proof: ZitadelProof | None = None
    visible_to_everyone: bool | None = None
    coaz: tuple[Mapping[str, Any], ...] | None = None


Check = Callable[[Any], bool]


def _boolean(value: Any) -> bool:
    return isinstance(value, bool)


def _names(value: Any) -> bool:
    return isinstance(value, list) and all(isinstance(one, str) and one != "" for one in value)


def _positive(value: Any) -> bool:
    return type(value) in (int, float) and value == int(value) and value > 0


_LOGIN: dict[str, Check] = {"mfa": _boolean, "maxAgeSeconds": _positive, "acr": _names}
_TEAM: dict[str, Check] = {
    "required": _boolean,
    "argument": lambda value: isinstance(value, str) and value != "",
}


def _shape(value: Any, fields: Mapping[str, Check]) -> bool:
    return isinstance(value, Mapping) and all(
        key in fields and fields[key](one) for key, one in value.items()
    )


_ACCESS: dict[str, Check] = {
    "public": _boolean,
    "scopes": _names,
    "roles": _names,
    "callers": lambda v: (
        isinstance(v, list) and bool(v) and all(c in ("user", "service") for c in v)
    ),
    "team": lambda v: _shape(v, _TEAM),
    "login": lambda v: _shape(v, _LOGIN),
    "visibleToEveryone": _boolean,
    "proof": lambda v: v == "dpop",
}


def parse_policy(value: Any) -> ZitadelPolicy:
    """The rules of an ``_meta`` value. A field with an unknown name or type is refused."""
    if not _shape(value, _ACCESS) or (value.get("public") is True and len(value) != 1):
        raise config_invalid("access")

    def texts(name: str) -> tuple[str, ...] | None:
        found = value.get(name)
        return None if found is None else tuple(found)

    team, login = value.get("team"), value.get("login")
    acr = None if login is None else login.get("acr")
    return ZitadelPolicy(
        public=value.get("public"),
        scopes=texts("scopes"),
        roles=texts("roles"),
        callers=texts("callers"),
        team=None if team is None else ZitadelTeamRule(team.get("required"), team.get("argument")),
        login=None
        if login is None
        else ZitadelLoginRule(
            login.get("mfa"),
            None if login.get("maxAgeSeconds") is None else int(login["maxAgeSeconds"]),
            None if acr is None else tuple(acr),
        ),
        proof=value.get("proof"),
        visible_to_everyone=value.get("visibleToEveryone"),
    )


def create(
    *,
    public: bool | None = None,
    scopes: Sequence[ZitadelScope | str] | None = None,
    roles: Sequence[ZitadelRole | str] | None = None,
    callers: Sequence[str] | None = None,
    team: ZitadelTeamRule | Mapping[str, Any] | None = None,
    login: ZitadelLoginRule | Mapping[str, Any] | None = None,
    proof: ZitadelProof | None = None,
    visible_to_everyone: bool | None = None,
    coaz: Sequence[Mapping[str, Any]] | None = None,
) -> dict[str, Any]:
    """The ``meta`` of a tool, prompt or resource."""

    def record(value: Any) -> Any:
        if isinstance(value, ZitadelTeamRule):
            value = {"required": value.required, "argument": value.argument}
        elif isinstance(value, ZitadelLoginRule):
            value = {
                "mfa": value.mfa,
                "maxAgeSeconds": value.max_age_seconds,
                "acr": None if value.acr is None else list(value.acr),
            }
        return None if value is None else {k: v for k, v in value.items() if v is not None}

    access = {
        "public": public,
        "scopes": None if scopes is None else [str(s) for s in scopes],
        "roles": None if roles is None else [str(r) for r in roles],
        "callers": None if callers is None else [str(c) for c in callers],
        "team": record(team),
        "login": record(login),
        "proof": proof,
        "visibleToEveryone": visible_to_everyone,
    }
    access = {k: v for k, v in access.items() if v is not None}
    questions = list(coaz or ())
    for one in questions:
        check_coaz(one)
    caller = {"type": "identity", "id": "$token.sub"}
    meta: dict[str, Any] = {}
    if access:
        parse_policy(access)
        meta[ACCESS_KEY] = access
    if len(questions) == 1:
        meta[COAZ_KEY] = {"evaluation": {**questions[0], "subject": caller}}
    elif questions:
        meta[COAZ_KEY] = {
            "subject": caller,
            "evaluations": [
                {k: v for k, v in one.items() if k in ("action", "resource", "context")}
                for one in questions
            ],
        }
    return meta


def roles(*names: ZitadelRole | str) -> dict[str, Any]:
    return create(roles=names)


def scopes(*names: ZitadelScope | str) -> dict[str, Any]:
    return create(scopes=names)


def arg(name: str) -> str:
    return f"$params.arguments.{name}"


def coaz(action: str, resource_type: str, id: str) -> dict[str, Any]:
    return create(
        coaz=[{"action": {"name": action}, "resource": {"type": resource_type, "id": id}}]
    )
