"""The OIDC login with PKCE: start and callback."""

from __future__ import annotations

import contextlib
import hashlib
from collections.abc import Callable, Mapping, Sequence
from dataclasses import dataclass
from typing import Protocol
from urllib.parse import urlencode, urlsplit, urlunsplit

from zitadel_auth.authorize.authorize import (
    ZitadelAssurance,
    ZitadelAssuranceStep,
    ZitadelAuthorizeAnswer,
    ZitadelAuthorizeRequest,
    ZitadelAuthorizeStep,
    ZitadelIssuerStep,
    ZitadelPkceStep,
    ZitadelResourceStep,
    ZitadelStateStep,
    meets_assurance,
    random_value,
)
from zitadel_auth.config.config import ZitadelAuthConfig
from zitadel_auth.dialect.dialect import ZitadelDialect
from zitadel_auth.failure.failure import ZitadelAuthError, config_invalid
from zitadel_auth.grant.grant import ZitadelCodeGrant, ZitadelTokenClient, ZitadelTokenSet
from zitadel_auth.identifier.identifier import ZitadelResourceUrl, ZitadelScope
from zitadel_auth.internal.text import b64url
from zitadel_auth.jose.jose import ZitadelAlgorithm, ZitadelJwt
from zitadel_auth.jose.keyset import ZitadelKeySet
from zitadel_auth.login.redirect import (
    ATTEMPT_SECONDS,
    ZitadelAttemptCookie,
    ZitadelLoginAttempt,
    ZitadelRedirect,
    ZitadelReturnTo,
)
from zitadel_auth.metadata.metadata import ZitadelServerMetadata
from zitadel_auth.port.port import ZitadelServices
from zitadel_auth.port.transport import Request
from zitadel_auth.session.session import ZitadelSessions, ZitadelUserSession
from zitadel_auth.telemetry.telemetry import ZitadelAttributes, observe, server


@dataclass(frozen=True, kw_only=True)
class ZitadelLoginStartOptions:
    return_to: str | None = None
    scopes: Sequence[ZitadelScope] = ()
    team: str | None = None
    login_hint: str | None = None
    idp_hint: str | None = None
    ui_locales: Sequence[str] = ()
    prompt: str | None = None
    assurance: ZitadelAssurance | None = None
    resources: Sequence[str] = ()
    projects: Mapping[str, str] | None = None


@dataclass(frozen=True)
class ZitadelLoginResult:
    session: ZitadelUserSession
    cookies: tuple[str, ...]
    return_to: str


class ZitadelLoginHook(Protocol):
    def after_login(self, session: ZitadelUserSession) -> ZitadelUserSession: ...


def _projects_of(start: ZitadelLoginStartOptions) -> list[str]:
    projects = start.projects or {}
    if any(resource not in start.resources for resource in projects):
        raise config_invalid("projects")
    return [projects[r] for r in start.resources if r in projects]


@dataclass(kw_only=True)
class ZitadelLoginParts:
    config: ZitadelAuthConfig
    services: ZitadelServices
    dialect: ZitadelDialect
    token_client: ZitadelTokenClient
    metadata: Callable[[], ZitadelServerMetadata]
    keys: Callable[[], ZitadelKeySet]
    sessions: ZitadelSessions | None = None
    attempts: ZitadelAttemptCookie | None = None
    algorithms: Sequence[ZitadelAlgorithm] | None = None
    steps: Sequence[ZitadelAuthorizeStep] = ()
    hooks: Sequence[ZitadelLoginHook] = ()
    mfa_acr_values: Sequence[str] = ("mfa",)


_RESERVED = (
    "state",
    "nonce",
    "code_challenge",
    "code_challenge_method",
    "client_id",
    "redirect_uri",
    "response_type",
    "scope",
    "request",
)


def _values(request: ZitadelAuthorizeRequest) -> list[list[str]]:
    return [[v for k, v in request.params if k == name] for name in _RESERVED]


class ZitadelLogin:
    def __init__(self, parts: ZitadelLoginParts) -> None:
        self._parts = parts

    def start(
        self, start: ZitadelLoginStartOptions | None = None, *, request: Request | None = None
    ) -> ZitadelRedirect:
        start = start or ZitadelLoginStartOptions()
        redirect_url = self._redirect_url()
        _, attempts = self._web()
        names = [type(s).__name__ for s in (*self._steps(start), *self._parts.steps)]
        attributes = {
            ZitadelAttributes.AUTHORIZE_STEPS: names,
            **server(self._parts.config.issuer),
        }
        with observe(ZitadelAttributes.SPAN_LOGIN_START, attributes):
            location, attempt = self.prepare(start, redirect_url)
        previous = [] if request is None else attempts.read(request)
        return ZitadelRedirect(location, (attempts.write([*previous, attempt]),))

    def prepare(
        self, start: ZitadelLoginStartOptions, redirect_url: str
    ) -> tuple[str, ZitadelLoginAttempt]:
        """The address at the issuer, and what the callback is checked against."""
        parts = self._parts
        config = parts.config
        metadata = parts.metadata()
        if metadata.authorization_endpoint is None:
            raise ZitadelAuthError("server_refused")
        scopes = [
            "openid",
            # The configured scopes replace the default, `offline_access`.
            *(config.scopes or ["offline_access"]),
            *start.scopes,
            *parts.dialect.scopes(start.team, start.idp_hint, _projects_of(start)),
        ]
        params = [
            ("response_type", "code"),
            ("client_id", str(config.client_id)),
            ("redirect_uri", redirect_url),
            ("scope", " ".join(dict.fromkeys(str(s) for s in scopes))),
        ]
        extra = {
            "login_hint": start.login_hint,
            "ui_locales": " ".join(start.ui_locales),
            "prompt": start.prompt,
        }
        params += [(name, value) for name, value in extra.items() if value]
        request = ZitadelAuthorizeRequest(tuple(params))
        for step in self._steps(start):
            request = step.prepare(request)
        protected = _values(request)
        for step in parts.steps:
            request = step.prepare(request)
        if _values(request) != protected:
            raise config_invalid("authorizeSteps")
        url = urlsplit(metadata.authorization_endpoint)
        query = urlencode(request.params, safe="*")
        if url.query:
            query = f"{url.query}&{query}"
        location = urlunsplit(url._replace(query=query))
        assert request.state and request.nonce and request.verifier
        attempt = ZitadelLoginAttempt(
            state=request.state,
            nonce=request.nonce,
            verifier=request.verifier,
            return_to=ZitadelReturnTo.resolve(
                start.return_to, redirect_url, config.default_return_to or "/"
            ),
            created_at=int(parts.services.clock.now()),
            team=start.team,
            assurance=start.assurance,
            resources=tuple(str(r) for r in start.resources) or None,
            scopes=tuple(dict(request.params).get("scope", "").split(" ")),
            projects=None
            if start.projects is None
            else {str(k): str(v) for k, v in start.projects.items()},
        )
        return location, attempt

    def finish(self, request: Request) -> ZitadelLoginResult:
        with observe(ZitadelAttributes.SPAN_LOGIN_CALLBACK, server(self._parts.config.issuer)):
            return self._finish(request)

    def _finish(self, request: Request) -> ZitadelLoginResult:
        redirect_url = self._redirect_url()
        sessions, attempts = self._web()
        params = request.query
        pending = attempts.read(request)
        state = next(iter(params.get("state", [])), None)
        attempt = next((one for one in pending if one.state == state), None)
        if attempt is None:
            raise ZitadelAuthError("callback_invalid")
        _, session = self.accept(params, attempt, redirect_url)
        cookies = sessions.save(session)
        rest = [one for one in pending if one is not attempt]
        return ZitadelLoginResult(
            session,
            (*cookies, attempts.write(rest)),
            ZitadelReturnTo.resolve(
                attempt.return_to, redirect_url, self._parts.config.default_return_to or "/"
            ),
        )

    def accept(
        self,
        params: Mapping[str, Sequence[str]],
        attempt: ZitadelLoginAttempt,
        redirect_url: str,
    ) -> tuple[ZitadelTokenSet, ZitadelUserSession]:
        parts = self._parts
        metadata = parts.metadata()
        answer = ZitadelAuthorizeAnswer(
            params=params,
            state=attempt.state,
            nonce=attempt.nonce,
            verifier=attempt.verifier,
            issuer=metadata.issuer,
            issuer_required=metadata.authorization_response_iss_parameter_supported,
        )
        for step in (*self._steps(ZitadelLoginStartOptions()), *parts.steps):
            answer = step.accept(answer)

        def first(name: str) -> str | None:
            return next(iter(params.get(name, [])), None)

        refused = first("error")
        if refused is not None:
            raise ZitadelAuthError(
                "login_refused",
                server_error=refused,
                server_description=first("error_description"),
            )
        code = first("code")
        if not code:
            raise ZitadelAuthError("callback_invalid")
        once = f"zitadel:attempt:{b64url(hashlib.sha256(attempt.state.encode()).digest())}"
        if not parts.services.cache.add_if_absent(once, ATTEMPT_SECONDS):
            raise ZitadelAuthError("callback_invalid")
        resources = [ZitadelResourceUrl.from_string(r) for r in attempt.resources or ()]
        try:
            tokens = parts.token_client.request(
                ZitadelCodeGrant(
                    code=code,
                    verifier=attempt.verifier,
                    redirect_url=redirect_url,
                    resources=resources,
                )
            )
        except Exception:
            # A refused code must not hold a place in the cache, which anybody can
            # fill with made-up answers. The entry ends after a second.
            with contextlib.suppress(Exception):
                parts.services.cache.put(once, "", 1)
            raise
        if not tokens.scopes:
            asked = tuple(ZitadelScope.from_string(s) for s in attempt.scopes or () if s)
            tokens = ZitadelTokenSet(**{**tokens.__dict__, "scopes": asked})
        session = self._new_session(tokens, attempt.nonce)
        self._check_asked(session, attempt)
        if attempt.resources:
            # Only these can get an own token later.
            projects = attempt.projects or {}
            session = session.replace(
                requested_resources={
                    ZitadelResourceUrl.from_string(r): projects.get(r) for r in attempt.resources
                }
            )
        for hook in parts.hooks:
            session = _run(hook, session)
        return tokens, session

    def _web(self) -> tuple[ZitadelSessions, ZitadelAttemptCookie]:
        if self._parts.sessions is None or self._parts.attempts is None:
            raise config_invalid("secrets")
        return self._parts.sessions, self._parts.attempts

    def _new_session(self, tokens: ZitadelTokenSet, nonce: str) -> ZitadelUserSession:
        parts = self._parts
        if tokens.id_token is None:
            raise ZitadelAuthError("token_invalid")
        metadata = parts.metadata()
        keys = parts.keys()
        claims = ZitadelJwt(
            clock=parts.services.clock,
            leeway_seconds=_leeway(parts.config),
            algorithms=parts.algorithms,
        ).verify(
            tokens.id_token.reveal(),
            keys.keys,
            issuer=metadata.issuer,
            audiences=[str(parts.config.client_id)],
        )
        # A token that names the party it was issued to must name this application.
        if "azp" in claims and claims["azp"] != str(parts.config.client_id):
            raise ZitadelAuthError("token_invalid")
        if claims.get("nonce") != nonce:
            raise ZitadelAuthError("token_invalid")
        principal = parts.dialect.principal(claims)
        dropped = ("nonce", "at_hash", "c_hash", "exp", "iat")
        sid = claims.get("sid")
        now = parts.services.clock.now()
        return ZitadelUserSession(
            clock=parts.services.clock,
            id=random_value(parts.services.random),
            user_id=principal.id,
            server_session_id=sid if isinstance(sid, str) else None,
            team=principal.team,
            auth_time=principal.auth_time,
            acr=principal.acr,
            amr=principal.amr,
            actor=principal.actor,
            claims={k: v for k, v in claims.items() if k not in dropped},
            tokens=tokens,
            created_at=now,
            last_used=now,
        )

    def _check_asked(self, session: ZitadelUserSession, attempt: ZitadelLoginAttempt) -> None:
        if attempt.team is not None and session.team != attempt.team:
            raise ZitadelAuthError("login_refused")
        parts = self._parts
        if attempt.assurance is not None and not meets_assurance(
            attempt.assurance,
            acr=session.acr,
            amr=session.amr,
            auth_time=session.auth_time,
            now=parts.services.clock.now(),
            leeway_seconds=_leeway(parts.config),
            mfa_acr_values=parts.mfa_acr_values,
        ):
            raise ZitadelAuthError("assurance_required")

    def _steps(self, start: ZitadelLoginStartOptions) -> list[ZitadelAuthorizeStep]:
        random = self._parts.services.random
        steps: list[ZitadelAuthorizeStep] = [
            ZitadelStateStep(random),
            ZitadelPkceStep(random),
            ZitadelIssuerStep(),
        ]
        if start.resources:
            steps.append(ZitadelResourceStep(start.resources))
        if start.assurance:
            steps.append(ZitadelAssuranceStep(start.assurance, self._parts.mfa_acr_values))
        return steps

    def _redirect_url(self) -> str:
        if self._parts.config.redirect_url is None:
            raise config_invalid("redirectUrl")
        return self._parts.config.redirect_url


def _leeway(config: ZitadelAuthConfig) -> float:
    return 60 if config.leeway_seconds is None else config.leeway_seconds


def _run(hook: ZitadelLoginHook, session: ZitadelUserSession) -> ZitadelUserSession:
    try:
        updated = hook.after_login(session)
    except ZitadelAuthError as cause:
        if cause.code == "login_refused":
            raise
        raise ZitadelAuthError("login_refused", cause=cause) from cause
    except Exception as cause:
        raise ZitadelAuthError("login_refused", cause=cause) from cause
    if (
        updated.user_id != session.user_id
        or updated.server_session_id != session.server_session_id
        or updated.tokens is not session.tokens
    ):
        raise config_invalid("loginHooks")
    return updated
