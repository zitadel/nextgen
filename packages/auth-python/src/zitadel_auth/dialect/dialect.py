"""Principals, and how the claims of ZITADEL v4 and v5 are read."""

from __future__ import annotations

from collections.abc import Mapping, Sequence
from dataclasses import dataclass
from typing import Any, Protocol

from zitadel_auth.credential.token import ZitadelAccessToken
from zitadel_auth.failure.failure import ZitadelAuthError, config_invalid
from zitadel_auth.identifier.identifier import ZitadelRole, ZitadelScope


class ZitadelPrincipalKind:
    USER = "user"
    SERVICE = "service"


class ZitadelPrincipal:
    """Who calls: a person or a service, with roles, scopes and the claims of the token."""

    def __init__(
        self,
        *,
        kind: str,
        id: str,
        team: str | None = None,
        client_id: str | None = None,
        roles: Mapping[str, Sequence[str]] | None = None,
        scopes: Sequence[ZitadelScope] = (),
        acr: str | None = None,
        amr: Sequence[str] = (),
        auth_time: float | None = None,
        actor: str | None = None,
        claims: Mapping[str, Any] | None = None,
        token: ZitadelAccessToken | None = None,
    ) -> None:
        self.kind = kind
        self.id = id
        self.team = team
        self.client_id = client_id
        self.scopes = tuple(scopes)
        self.acr = acr
        self.amr = tuple(amr)
        self.auth_time = auth_time
        self.actor = actor
        self.claims = dict(claims or {})
        self._roles = {role: tuple(teams) for role, teams in (roles or {}).items()}
        self._token = token

    @property
    def token(self) -> ZitadelAccessToken | None:
        return self._token

    def roles(self, team: str | None = None) -> tuple[ZitadelRole, ...]:
        names = sorted(r for r, teams in self._roles.items() if team is None or team in teams)
        return tuple(ZitadelRole.from_string(name) for name in names)

    def has_role(self, role: ZitadelRole, team: str | None = None) -> bool:
        return role in self.roles(team)

    def holds(self, role: ZitadelRole, team: str | None = None) -> bool:
        """The role in one team, the active one by default."""
        team = self.team if team is None else team
        return team is not None and team in self._roles.get(role.value, ())

    def with_team(self, team: str) -> ZitadelPrincipal:
        return ZitadelPrincipal(
            kind=self.kind, id=self.id, team=team, client_id=self.client_id, roles=self._roles,
            scopes=self.scopes, acr=self.acr, amr=self.amr, auth_time=self.auth_time,
            actor=self.actor, claims=self.claims, token=self._token,
        )  # fmt: skip

    def has_scope(self, scope: ZitadelScope) -> bool:
        return scope in self.scopes

    def to_dict(self) -> dict[str, Any]:
        """Without the token and the claims, safe to log."""
        values: dict[str, Any] = {
            "kind": self.kind,
            "id": self.id,
            "team": self.team,
            "clientId": self.client_id,
            "roles": [r.value for r in self.roles()],
            "scopes": [s.value for s in self.scopes],
            "actor": self.actor,
        }
        return {k: v for k, v in values.items() if v is not None}

    def __repr__(self) -> str:
        return f"ZitadelPrincipal({self.kind} {self.id!r})"


@dataclass(frozen=True)
class ZitadelExpectation:
    issuer: str
    audiences: tuple[str, ...]
    token_type: str | None = None


def check_expectation(want: ZitadelExpectation) -> None:
    if not want.issuer or not want.audiences or any(not one for one in want.audiences):
        raise config_invalid("expectation")


class ZitadelTokenVerifier(Protocol):
    def verify(self, token: ZitadelAccessToken, want: ZitadelExpectation) -> ZitadelPrincipal: ...


class ZitadelDialect(Protocol):
    def scopes(
        self, team: str | None, idp_hint: str | None, projects: Sequence[str]
    ) -> Sequence[ZitadelScope]: ...

    def principal(
        self, claims: Mapping[str, Any], token: ZitadelAccessToken | None = None
    ) -> ZitadelPrincipal: ...


def _text(value: Any) -> str | None:
    return value if isinstance(value, str) and value else None


def _texts(value: Any) -> list[str]:
    items = value if isinstance(value, list) else [value]
    return [item for item in items if isinstance(item, str) and item]


def _record(value: Any) -> dict[str, Any]:
    return value if isinstance(value, dict) else {}


def _number(value: Any) -> bool:
    return type(value) in (int, float)


def _audience_has_client(claims: Mapping[str, Any]) -> bool:
    """Whether the client of the token is in its audience, as the access token of a person is."""
    client_id = _text(claims.get("client_id"))
    return client_id is not None and client_id in _texts(claims.get("aud"))


def _delegated(claims: Mapping[str, Any]) -> bool:
    """Whether a delegation issued the token, which names the person in delegation_id."""
    delegation = _text(claims.get("delegation_id"))
    return delegation is not None and delegation != ""


def _principal(
    claims: Mapping[str, Any],
    token: ZitadelAccessToken | None,
    team: str | None,
    roles: Mapping[str, Sequence[str]],
    person_signal: bool = False,
) -> ZitadelPrincipal:
    subject = _text(claims.get("sub"))
    if subject is None:
        raise ZitadelAuthError("token_invalid")
    client_id = _text(claims.get("client_id"))
    auth_time = claims.get("auth_time")
    # A machine token of ZITADEL v4 has the account name of the machine as client_id, and its
    # introspection has amr and auth_time too. A machine is never in its own audience.
    machine = client_id is not None and (
        client_id == subject
        or (client_id == claims.get("username") and _text(claims.get("sid")) is None)
    )
    person = not machine and (
        _number(auth_time)
        or _text(claims.get("acr")) is not None
        or bool(_texts(claims.get("amr")))
        or _text(claims.get("sid")) is not None
        or person_signal
    )
    scope = claims.get("scope")
    scopes = scope.split(" ") if isinstance(scope, str) else _texts(scope)
    return ZitadelPrincipal(
        kind=ZitadelPrincipalKind.USER if person else ZitadelPrincipalKind.SERVICE,
        id=subject,
        team=team,
        client_id=client_id,
        roles=roles,
        scopes=[ZitadelScope.from_string(s) for s in scopes if s],
        acr=_text(claims.get("acr")),
        amr=_texts(claims.get("amr")),
        auth_time=auth_time if _number(auth_time) else None,
        actor=_text(_record(claims.get("act")).get("sub")),
        claims=claims,
        token=token,
    )


class ZitadelV4Dialect:
    def scopes(
        self, team: str | None, idp_hint: str | None, projects: Sequence[str] = ()
    ) -> tuple[ZitadelScope, ...]:
        names = ["urn:zitadel:iam:user:resourceowner", "urn:zitadel:iam:org:projects:roles"]
        if team is not None:
            names.append(f"urn:zitadel:iam:org:id:{team}")
        if idp_hint is not None:
            names.append(f"urn:zitadel:iam:org:idp:id:{idp_hint}")
        names += [f"urn:zitadel:iam:org:project:id:{p}:aud" for p in projects]
        return tuple(ZitadelScope.from_string(n) for n in names)

    def principal(
        self, claims: Mapping[str, Any], token: ZitadelAccessToken | None = None
    ) -> ZitadelPrincipal:
        # Roles are an object, `{role: {organizationId: domain}}`.
        roles = {
            role: list(_record(teams))
            for role, teams in _record(claims.get("urn:zitadel:iam:org:project:roles")).items()
        }
        team = _text(claims.get("urn:zitadel:iam:user:resourceowner:id"))
        return _principal(claims, token, team, roles, _audience_has_client(claims))


class ZitadelV5Dialect:
    def scopes(
        self, team: str | None, idp_hint: str | None, projects: Sequence[str] = ()
    ) -> tuple[ZitadelScope, ...]:
        names = []
        if team is not None:
            names.append(f"team:{team}")
        if idp_hint is not None:
            names.append(f"idp:{idp_hint}")
        return tuple(ZitadelScope.from_string(n) for n in names)

    def principal(
        self, claims: Mapping[str, Any], token: ZitadelAccessToken | None = None
    ) -> ZitadelPrincipal:
        team = _text(claims.get("team_id"))
        teams = [] if team is None else [team]
        return _principal(
            claims,
            token,
            team,
            {r: teams for r in _texts(claims.get("roles"))},
            _audience_has_client(claims) or _delegated(claims),
        )
