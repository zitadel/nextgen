"""The result of a guard, and how a handler runs behind one."""

from __future__ import annotations

import logging
import re
from collections.abc import Callable, Iterable, Sequence
from dataclasses import dataclass, field, replace
from typing import Any, Protocol
from urllib.parse import urlsplit

from zitadel_auth.credential.token import ZitadelAccessToken
from zitadel_auth.dialect.dialect import ZitadelPrincipal
from zitadel_auth.failure.failure import ZitadelAuthError, ZitadelChallenge, ZitadelProblem
from zitadel_auth.identifier.identifier import ZitadelRole, ZitadelScope
from zitadel_auth.internal.text import host_of, is_local_host
from zitadel_auth.permission.permission import ZitadelPermissions, ZitadelQuestion
from zitadel_auth.port.transport import Headers, Request, Response
from zitadel_auth.proof.dpop import carries_token
from zitadel_auth.session.session import (
    ZitadelOpenedSession,
    ZitadelSessions,
    ZitadelUserSession,
)
from zitadel_auth.session.sources import with_cookies
from zitadel_auth.telemetry.telemetry import ZitadelAttributes, observe

_log = logging.getLogger("zitadel_auth")


@dataclass
class ZitadelProceed:
    principal: ZitadelPrincipal | None = None
    session: ZitadelUserSession | None = None
    headers: Headers | None = None
    kind: str = "proceed"
    owner: object | None = None


@dataclass
class ZitadelRefuse:
    status: int
    code: str
    headers: Headers = field(default_factory=Headers)
    problem: ZitadelProblem | None = None
    cause: BaseException | None = None
    kind: str = "refuse"

    def to_response(self) -> Response:
        status = 500 if self.status < 400 else self.status
        if self.problem is not None:
            return self.problem.to_response(self.headers)
        return Response(status, self.headers.copy())


# Also a ZitadelRedirect, which has kind "redirect".
ZitadelGuardResult = Any


@dataclass(eq=False)
class ZitadelGuardContext:
    principal: ZitadelPrincipal | None = None
    session: ZitadelUserSession | None = None
    instance: object | None = field(default=None, repr=False, kw_only=True)


class ZitadelGuard(Protocol):
    def decide(
        self, request: Request, context: ZitadelGuardContext | None = None
    ) -> ZitadelGuardResult: ...


def refuse(
    status: int,
    code: str,
    *,
    challenge: ZitadelChallenge | Sequence[ZitadelChallenge] | None = None,
    headers: Headers | Iterable[tuple[str, str]] | None = None,
    problem_details: bool = False,
    cause: BaseException | None = None,
) -> ZitadelRefuse:
    out = Headers(headers or ())
    if isinstance(challenge, ZitadelChallenge):
        challenge = [challenge]
    for one in challenge or ():
        out.add("www-authenticate", str(one))
    problem = ZitadelProblem(title=str(code), status=status) if problem_details else None
    return ZitadelRefuse(status, str(code), out, problem, cause)


def refusal(error: BaseException, problem_details: bool = False) -> ZitadelRefuse:
    """The refusal for a library failure. Any other exception is raised."""
    if not isinstance(error, ZitadelAuthError):
        raise error
    if error.temporary:
        return refuse(
            429 if error.http_status == 429 else 503,
            error.code,
            headers=[("retry-after", "5")],
            problem_details=problem_details,
            cause=error,
        )
    return refuse(error.http_status, error.code, problem_details=problem_details, cause=error)


def allows(
    permissions: ZitadelPermissions,
    principal: ZitadelPrincipal,
    subjects: Sequence[ZitadelRole | ZitadelScope],
) -> bool:
    """Whether the deciders allow the principal every subject, a role or a scope.

    Each subject goes to the decider of its kind, the custom one when it answers that
    kind, else the built-in one. A decider that refuses, or fails in a way that is not
    temporary, denies. A temporary failure is raised, to be answered with ``refusal``.
    """
    if not subjects:
        return True
    try:
        answers = permissions.decide([ZitadelQuestion(principal, subject) for subject in subjects])
    except Exception as error:
        if isinstance(error, ZitadelAuthError) and error.temporary:
            raise
        return False
    return len(answers) == len(subjects) and all(answer.allowed is True for answer in answers)


def open_session(sessions: ZitadelSessions, request: Request) -> ZitadelOpenedSession:
    """The session of a request, opened once for each ``sessions``. A request that carries a token
    is decided by the token alone, so its session cookie is neither read nor renewed."""
    if carries_token(request):
        return ZitadelOpenedSession(None)
    opened: dict[ZitadelSessions, ZitadelOpenedSession] = request.__dict__.setdefault(
        "_zitadel_opened", {}
    )
    found = opened.get(sessions)
    if found is None:
        # A hosted session that could not be checked is asked for once per request.
        undecided = request.__dict__.setdefault("_zitadel_undecided", {})
        failed = undecided.get(sessions)
        if failed is not None:
            raise failed
        try:
            found = sessions.open(request)
        except ZitadelAuthError as error:
            if sessions.hosted is not None and error.code == "server_unavailable":
                undecided[sessions] = error
            raise
        opened[sessions] = found
    return found


def session_cookies(request: Request) -> list[str]:
    opened = request.__dict__.get("_zitadel_opened", {})
    return secured(request, [cookie for found in opened.values() for cookie in found.cookies])


def is_loopback(hostname: str) -> bool:
    name = hostname.strip("[]")
    return name.endswith(".localhost") or is_local_host(name)


def secured(request: Request, cookies: Sequence[str]) -> list[str]:
    """A cookie only travels over https, except to the own machine."""
    if is_loopback(urlsplit(request.url).hostname or ""):
        return list(cookies)
    return [
        c if any(p.strip().lower() == "secure" for p in c.split(";")) else f"{c}; Secure"
        for c in cookies
    ]


def unwritten(written: Iterable[str], cookies: Sequence[str]) -> list[str]:
    """The cookies that the handler did not write: its own cookie of a name wins."""
    names = {one.partition("=")[0].strip() for one in written}
    return [c for c in cookies if c.partition("=")[0].strip() not in names]


def with_session_cookies(response: Response, cookies: Sequence[str]) -> Response:
    if not cookies:
        return response
    out = with_cookies(response, unwritten(response.headers.get_all("set-cookie"), cookies))
    headers = out.headers.copy()
    headers.set("cache-control", "private, no-store")
    return replace(out, headers=headers)


def _guard_name(guard: ZitadelGuard) -> str:
    name = getattr(guard, "name", None)
    return name or re.sub(r"^Zitadel|Guards?$", "", type(guard).__name__).lower()


def _described(principal: ZitadelPrincipal) -> tuple[Any, ...]:
    """Every field that a check of a caller reads."""
    held = tuple(role.value for role in principal.roles() if principal.holds(role))
    return (
        principal.kind,
        principal.id,
        principal.team,
        principal.client_id,
        principal.acr,
        principal.amr,
        principal.auth_time,
        principal.actor,
        principal.claims,
        principal.scopes,
        held,
    )


def same_caller(one: ZitadelPrincipal, other: ZitadelPrincipal) -> bool:
    """Whether every check of one caller gives the same answer for the other."""
    return one is other or _described(one) == _described(other)


_CALLER = "_zitadel_caller"

SESSION_USER = "_zitadel_session_user"


_INSTANCE = "_zitadel_caller_instance"


def keep_caller(
    request: Request, principal: ZitadelPrincipal | None, instance: object | None = None
) -> None:
    """Sets the caller that an earlier guard of this request approved, and its instance."""
    if principal is not None:
        request.__dict__[_CALLER] = principal
        if instance is not None:
            request.__dict__.setdefault(_INSTANCE, instance)


def kept_caller(request: Request, instance: object | None = None) -> ZitadelPrincipal | None:
    """The caller that an earlier guard of this request approved. A guard of another instance than
    ``instance`` approves no caller of it."""
    found = request.__dict__.get(_INSTANCE)
    if instance is not None and found is not None and found is not instance:
        return None
    return request.__dict__.get(_CALLER)


def instance_of(guard: object) -> object | None:
    """The instance that a guard belongs to, by the permissions that its parts hold."""
    inner = getattr(guard, "_inner", None)
    if inner is not None:
        return instance_of(inner)
    parts = getattr(guard, "_parts", None)
    return getattr(guard, "_owned_by", None) if parts is None else parts.permissions


def _chained(
    request: Request, result: ZitadelGuardResult, instance: object | None
) -> ZitadelGuardResult:
    """Guards that run after each other are one chain, so they approve one caller."""
    if result.kind != "proceed" or result.principal is None:
        return result
    earlier = kept_caller(request)
    user = request.__dict__.get(SESSION_USER)
    if earlier is not None and not same_caller(earlier, result.principal):
        return refuse(403, "permission_missing")
    if user is not None and user != result.principal.id:
        return refuse(403, "permission_missing")
    keep_caller(request, result.principal, result.owner or instance)
    return result


def decide(guard: ZitadelGuard, request: Request) -> ZitadelGuardResult:
    """The decision of a guard, with its telemetry."""
    with observe(ZitadelAttributes.SPAN_GUARD_DECIDE) as attributes:
        result = _chained(request, guard.decide(request), instance_of(guard))
        attributes[ZitadelAttributes.GUARD_NAME] = _guard_name(guard)
        attributes[ZitadelAttributes.GUARD_RESULT] = result.kind
        if result.kind == "refuse":
            attributes[ZitadelAttributes.ERROR_CODE] = result.code
            # Only the code and the status: a cause can hold a token or a secret.
            _log.info("zitadel_auth: refused %s (%s)", result.code, result.status)
        return result


def refused_response(request: Request, result: ZitadelGuardResult) -> Response:
    """The answer for a result that does not proceed."""
    if result.kind == "redirect":
        response = Response(
            302, Headers({"location": result.location, "cache-control": "no-store"})
        )
        cookies = session_cookies(request) + secured(request, result.cookies)
        return with_session_cookies(response, cookies)
    if result.kind == "refuse":
        return with_session_cookies(result.to_response(), session_cookies(request))
    return Response(500)


def passed_response(request: Request, result: ZitadelProceed, answer: Response) -> Response:
    """The answer of a handler with the headers of the guard and the session cookies."""
    if result.headers is not None and len(result.headers):
        headers = answer.headers.copy()
        for name, value in result.headers:
            headers.add(name, value)
        answer = replace(answer, headers=headers)
    return with_session_cookies(answer, session_cookies(request))


def wrap(
    guard: ZitadelGuard, handler: Callable[[Request, ZitadelGuardContext], Response]
) -> Callable[[Request], Response]:
    """Runs the handler only when the guard proceeds."""

    def guarded(request: Request) -> Response:
        result = decide(guard, request)
        # Only a proceed runs the handler, whatever an own guard returns.
        if result.kind != "proceed":
            return refused_response(request, result)
        context = ZitadelGuardContext(result.principal, result.session)
        return passed_response(request, result, handler(request, context))

    return guarded


def cross_site(
    request: Request, sessions: ZitadelSessions, problem_details: bool = False
) -> ZitadelRefuse | None:
    if request.method in ("GET", "HEAD", "OPTIONS"):
        return None
    site = request.headers.get("sec-fetch-site")
    sent = request.headers.get("origin")
    hosted = sessions.hosted
    host = host_of(hosted.origin(request) if hosted else request.url)
    if site is not None:
        own = site in ("same-origin", "none")
    elif sent is None:
        own = True
    else:
        try:
            own = host_of(sent) == host and "://" in sent
        except ValueError:
            own = False
    if own:
        return None
    return refuse(403, "permission_missing", problem_details=problem_details)


def bearer_token(request: Request) -> ZitadelAccessToken | None:
    header = request.headers.get("authorization")
    bearer = header is not None and re.match(r"Bearer( |$)", header, re.I) is not None
    found = (
        re.fullmatch(r"Bearer +([A-Za-z0-9._~+/=-]+)", header, re.I)
        if bearer and header is not None
        else None
    )
    if "access_token" in request.query or (bearer and found is None):
        raise ZitadelAuthError("token_invalid", server_error="invalid_request")
    return None if found is None else ZitadelAccessToken(found[1])
