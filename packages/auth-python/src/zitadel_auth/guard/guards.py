"""The guards of a page or an API route."""

from __future__ import annotations

from collections.abc import Sequence
from dataclasses import dataclass, replace
from urllib.parse import urljoin, urlsplit

from zitadel_auth.authorize.authorize import (
    ZitadelAssurance,
    check_assurance,
    meets_assurance,
)
from zitadel_auth.config.config import (
    ZitadelSignInOptions,
    check_sign_in_options,
    parse_local_path,
)
from zitadel_auth.credential.token import ZitadelAccessToken
from zitadel_auth.dialect.dialect import (
    ZitadelDialect,
    ZitadelExpectation,
    ZitadelPrincipal,
    ZitadelPrincipalKind,
    ZitadelTokenVerifier,
    check_expectation,
)
from zitadel_auth.failure.failure import ZitadelAuthError, ZitadelChallenge, config_invalid
from zitadel_auth.guard.guard import (
    ZitadelGuard,
    ZitadelGuardContext,
    ZitadelGuardResult,
    ZitadelProceed,
    ZitadelRefuse,
    cross_site,
    instance_of,
    is_loopback,
    open_session,
    refusal,
    refuse,
    same_caller,
    secured,
)
from zitadel_auth.identifier.identifier import ZitadelRole, ZitadelScope
from zitadel_auth.login.login import ZitadelLogin, ZitadelLoginStartOptions
from zitadel_auth.login.redirect import ZitadelRedirect, login_page_url, pending_sign_in
from zitadel_auth.permission.permission import (
    ZitadelObjectRef,
    ZitadelPermissions,
    ZitadelQuestion,
    ZitadelSubject,
    subject_kind,
)
from zitadel_auth.port.port import ZitadelClock
from zitadel_auth.port.transport import Headers, Request
from zitadel_auth.proof.dpop import SentToken, binding_challenges, check_binding, read_token
from zitadel_auth.proof.signature import ZitadelProofChecker
from zitadel_auth.session.session import ZitadelSessions, ZitadelUserSession


@dataclass(eq=False)
class _Context(ZitadelGuardContext):
    # What the earlier guards of one ZitadelAllGuards passed. Only All creates it, so a
    # principal that a middleware put into a context never replaces a guard.
    passed: dict[int, ZitadelProceed] | None = None
    # The instance whose guard found the principal. Only its guards may reuse it.
    owner: object | None = None


def own_guard(guard: ZitadelGuard, permissions: ZitadelPermissions) -> None:
    """Makes a guard one of the instance with these permissions, so that it shares its caller."""
    setattr(guard, "_owned_by", permissions)  # noqa: B010


def _on_caller(
    principal: ZitadelPrincipal | None, result: ZitadelGuardResult
) -> ZitadelGuardResult:
    """A guard that found another caller than the chain returns refuses the chain."""
    if (
        principal is not None
        and result.kind == "proceed"
        and result.principal is not None
        and not same_caller(principal, result.principal)
    ):
        return refuse(403, "permission_missing")
    return result


def _authenticating(guard: ZitadelGuard) -> ZitadelGuard:
    """The guard that finds the caller for this one."""
    inner = getattr(guard, "_inner", None)
    return guard if inner is None else _authenticating(inner)


def _current(
    first: ZitadelGuard, request: Request, context: ZitadelGuardContext | None
) -> ZitadelGuardResult:
    # Inside ZitadelAllGuards a guard that already passed does not run again,
    # because a proof works once.
    chained = None
    if isinstance(context, _Context) and context.passed is not None:
        chained = context.principal
        found = context.passed.get(id(first))
        if found is not None:
            return found
        principal, session = context.principal, context.session
        if principal is not None and context.owner is instance_of(first):
            # A login guard only reads the session, which an earlier one did. A service
            # caller has no session, so it never passes a login guard this way.
            if isinstance(first, ZitadelLoginGuard) and principal.kind == ZitadelPrincipalKind.USER:
                return ZitadelProceed(principal, session)
            if isinstance(first, ZitadelRejectGuard) and first.repeats(session):
                return first.again(request, principal, session)
    return _on_caller(chained, first.decide(request, context))


def _browser_page(request: Request) -> bool:
    """Whether the request is a page load of a browser: a GET or HEAD that carries no
    Authorization header and accepts text/html. Only such a request is redirected to the login
    page; any other request without a session is refused with 401."""
    if request.method not in ("GET", "HEAD") or request.headers.get_all("authorization"):
        return False
    return any(
        part.split(";")[0].strip().lower() == "text/html"
        for value in request.headers.get_all("accept")
        for part in value.split(",")
    )


def _with_challenge(result: ZitadelGuardResult) -> ZitadelGuardResult:
    """The answer of a refusal that has no challenge yet, with the challenge of an API."""
    if result.kind != "refuse" or "www-authenticate" in result.headers:
        return result
    headers = result.headers.copy()
    for challenge in binding_challenges({}, "", ()):
        headers.add("www-authenticate", str(challenge))
    return replace(result, headers=headers)


def _api_login(request: Request, result: ZitadelGuardResult) -> ZitadelGuardResult:
    """The answer in place of a redirect to the login page: a 401 with a challenge. The cookies
    of the redirect are kept."""
    if result.kind == "redirect":
        cookies = secured(request, result.cookies)
        return refuse(
            401,
            "login_required",
            challenge=binding_challenges({}, "", ()),
            headers=[("set-cookie", cookie) for cookie in cookies],
        )
    return _with_challenge(result)


def _browser_only(request: Request, result: ZitadelGuardResult) -> ZitadelGuardResult:
    """Only a browser page load is redirected to the login page. Any other caller without a
    session gets 401 with a challenge, from the login guard and from every guard after it."""
    if _browser_page(request):
        return result
    signed_out = result.kind == "redirect" or (
        result.kind == "refuse" and result.status == 401 and result.code == "login_required"
    )
    return _api_login(request, result) if signed_out else result


@dataclass(kw_only=True)
class ZitadelGuardParts:
    dialect: ZitadelDialect
    verifier: ZitadelTokenVerifier
    permissions: ZitadelPermissions
    clock: ZitadelClock
    leeway_seconds: float = 60
    mfa_acr_values: Sequence[str] = ("mfa",)
    sessions: ZitadelSessions | None = None
    login: ZitadelLogin | None = None
    login_path: str | None = None
    sign_in: ZitadelSignInOptions | None = None


def _same_path(one: str, other: str) -> bool:
    return one.rstrip("/") == other.rstrip("/")


def _loop(setting: str) -> ZitadelRefuse:
    return refuse(500, "config_invalid", cause=config_invalid(setting))


def _start_login(
    login: ZitadelLogin, request: Request, assurance: ZitadelAssurance | None = None
) -> ZitadelGuardResult:
    parts = urlsplit(request.url)
    return_to = f"{parts.path}?{parts.query}" if parts.query else parts.path
    try:
        return login.start(
            ZitadelLoginStartOptions(return_to=return_to, assurance=assurance), request=request
        )
    except ZitadelAuthError as error:
        return refusal(error)


_ENDED = ("login_required", "renewal_refused")


class ZitadelLoginGuard:
    def __init__(
        self, parts: ZitadelGuardParts, *, sign_in: ZitadelSignInOptions | None = None
    ) -> None:
        # Only the login page of the hosted mode reads the sign-in options.
        if sign_in is not None and parts.login_path is None:
            raise config_invalid("signIn")
        self._parts = parts if sign_in is None else replace(parts, sign_in=sign_in)

    def decide(
        self, request: Request, context: ZitadelGuardContext | None = None
    ) -> ZitadelGuardResult:
        try:
            sessions = self._parts.sessions
            session = None if sessions is None else open_session(sessions, request).session
            if sessions is None or session is None:
                return self._login(request)
            session.access_token()
            return cross_site(request, sessions) or ZitadelProceed(
                session.principal(self._parts.dialect), session
            )
        except ZitadelAuthError as error:
            if error.code in _ENDED:
                return self._login(request)
            return refusal(error)

    def _login(self, request: Request) -> ZitadelGuardResult:
        parts = self._parts
        if not _browser_page(request):
            return _browser_only(request, refuse(401, "login_required"))
        if parts.login_path is not None:
            return self._page(request, parts.login_path)
        if parts.login is None:
            return refuse(401, "login_required")
        return _start_login(parts.login, request)

    def _page(self, request: Request, login_path: str) -> ZitadelGuardResult:
        """The login page of the hosted mode, which the application serves."""
        sign_in = self._parts.sign_in or ZitadelSignInOptions()
        try:
            check_sign_in_options(sign_in)
        except ZitadelAuthError as error:
            return refuse(500, "config_invalid", cause=error)
        location = login_page_url(login_path, request.url, sign_in)
        # The login page itself is behind this guard.
        if _same_path(urlsplit(urljoin(request.url, location)).path, request.path):
            return _loop("loginPath")
        return ZitadelRedirect(location)


class ZitadelSignedOutGuard:
    def __init__(self, parts: ZitadelGuardParts, redirect_to: str = "/") -> None:
        if parse_local_path(redirect_to) is None:
            raise config_invalid("redirectTo")
        if parts.sessions is None:
            raise config_invalid("sessionSource")
        self._parts = parts
        self._sessions = parts.sessions
        self._redirect_to = redirect_to

    def decide(
        self, request: Request, context: ZitadelGuardContext | None = None
    ) -> ZitadelGuardResult:
        try:
            session = open_session(self._sessions, request).session
            if session is None:
                return ZitadelProceed()
            session.access_token()
            if pending_sign_in(request.query):
                return ZitadelProceed(session.principal(self._parts.dialect), session)
            target = urlsplit(urljoin(request.url, self._redirect_to)).path
            if _same_path(target, request.path):
                return _loop("redirectTo")
            return ZitadelRedirect(self._redirect_to)
        except ZitadelAuthError as error:
            gone = error.code in _ENDED or (
                self._sessions.hosted is not None and error.code == "server_unavailable"
            )
            return ZitadelProceed() if gone else refusal(error)


@dataclass(frozen=True)
class ZitadelProofRequirement:
    address: str
    checkers: Sequence[ZitadelProofChecker]


def _secure_address(address: str) -> bool:
    parts = urlsplit(address)
    if not parts.hostname:
        return False
    return parts.scheme == "https" or (parts.scheme == "http" and is_loopback(parts.hostname))


class ZitadelRejectGuard:
    """Refuses instead of redirecting. With an expectation it also accepts tokens."""

    def __init__(
        self,
        parts: ZitadelGuardParts,
        *,
        callers: Sequence[str] = ("user",),
        expectation: ZitadelExpectation | None = None,
        proofs: ZitadelProofRequirement | None = None,
        problem_details: bool = False,
    ) -> None:
        self._parts = parts
        self._callers = tuple(callers)
        self._expectation = expectation
        self._proofs = proofs
        self._problem_details = problem_details
        if not self._callers:
            raise config_invalid("callers")
        if expectation is not None:
            check_expectation(expectation)
        elif "service" in self._callers:
            raise config_invalid("expectation")
        if proofs is not None and (
            not _secure_address(proofs.address)
            or expectation is None
            or not proofs.checkers
            or any(not c for c in proofs.checkers)
        ):
            raise config_invalid("proofs")

    def decide(
        self, request: Request, context: ZitadelGuardContext | None = None
    ) -> ZitadelGuardResult:
        if self._expectation is not None:
            sent = read_token(request)
            if sent.invalid:
                return self._invalid(sent)
            if sent.scheme:
                return self._token(request, sent, self._expectation)
        try:
            sessions = self._parts.sessions
            session = None if sessions is None else open_session(sessions, request).session
            if session is not None:
                session.access_token()
            if sessions is None or session is None:
                return self._login_required()
            principal = session.principal(self._parts.dialect)
            return cross_site(request, sessions, self._problem_details) or self._pass(
                ZitadelProceed(principal, session)
            )
        except ZitadelAuthError as error:
            # The session ended, so the caller has to log in again.
            if error.code in _ENDED:
                return self._login_required()
            return refusal(error, self._problem_details)

    def repeats(self, session: ZitadelUserSession | None) -> bool:
        return self._proofs is None and (self._parts.sessions is not None or session is None)

    def again(
        self,
        request: Request,
        principal: ZitadelPrincipal,
        session: ZitadelUserSession | None,
    ) -> ZitadelGuardResult:
        if self._expectation is not None:
            sent = read_token(request)
            if sent.invalid:
                return self._invalid(sent)
            if sent.scheme:
                verified = self._verify(request, sent, self._expectation)
                if isinstance(verified, ZitadelRefuse):
                    return verified
        return self._pass(ZitadelProceed(principal, session))

    def _invalid(self, sent: SentToken) -> ZitadelRefuse:
        return refuse(
            400,
            "token_invalid",
            challenge=self._challenges(sent.scheme, "invalid_request"),
            problem_details=self._problem_details,
        )

    def _verify(
        self, request: Request, sent: SentToken, expectation: ZitadelExpectation
    ) -> ZitadelPrincipal | ZitadelRefuse:
        try:
            token = ZitadelAccessToken(sent.token or "")
            return self._parts.verifier.verify(token, expectation)
        except ZitadelAuthError as error:
            refused = refusal(error, self._problem_details)
            if refused.status != 401:
                return refused
            return refuse(
                401,
                refused.code,
                challenge=self._challenges(sent.scheme, "invalid_token"),
                problem_details=self._problem_details,
                cause=error,
            )

    def _token(
        self, request: Request, sent: SentToken, expectation: ZitadelExpectation
    ) -> ZitadelGuardResult:
        principal = self._verify(request, sent, expectation)
        if isinstance(principal, ZitadelRefuse):
            return principal
        proofs = self._proofs
        headers, refused = check_binding(
            request,
            None if proofs is None else proofs.address,
            sent.scheme,
            principal.claims,
            () if proofs is None else proofs.checkers,
        )
        if refused is not None:
            if refused.status != 401 and refused.cause is not None:
                return refusal(refused.cause, self._problem_details)
            return refuse(
                401,
                refused.code,
                challenge=self._challenges(sent.scheme, refused.name),
                headers=headers,
                problem_details=self._problem_details,
                cause=refused.cause,
            )
        return self._pass(ZitadelProceed(principal, headers=headers))

    def _challenges(self, scheme: str, error: str | None = None) -> list[ZitadelChallenge]:
        checkers = () if self._proofs is None else self._proofs.checkers
        return binding_challenges({"error": error}, scheme, checkers)

    def _login_required(self) -> ZitadelRefuse:
        return refuse(
            401,
            "login_required",
            challenge=self._challenges(""),
            problem_details=self._problem_details,
        )

    def _pass(self, result: ZitadelProceed) -> ZitadelGuardResult:
        assert result.principal is not None
        if result.principal.kind in self._callers:
            return result
        return refuse(403, "permission_missing", problem_details=self._problem_details)


class ZitadelPermissionGuard:
    def __init__(
        self,
        first: ZitadelGuard,
        permissions: ZitadelPermissions,
        subject: ZitadelSubject,
        *,
        object: ZitadelObjectRef | None = None,
        team: str | None = None,
    ) -> None:
        kind = subject_kind(subject)
        if isinstance(subject, ZitadelRole) and subject.value == "":
            raise config_invalid("role")
        if not permissions.can_answer(kind):
            raise config_invalid("decider")
        if object is not None and kind != "action":
            raise config_invalid("object")
        if team is not None and not permissions.reads_team(kind):
            raise config_invalid("team")
        self._inner = first
        self._permissions = permissions
        self._subject = subject
        self._object = object
        self._team = team

    def decide(
        self, request: Request, context: ZitadelGuardContext | None = None
    ) -> ZitadelGuardResult:
        result = _browser_only(request, _current(self._inner, request, context))
        if result.kind != "proceed":
            return result
        if result.principal is None:
            return refuse(403, "permission_missing")
        try:
            question = ZitadelQuestion(result.principal, self._subject, self._object, self._team)
            answers = self._permissions.decide([question])
            return result if answers[0].allowed else refuse(403, "permission_missing")
        except Exception as error:
            # A decider that cannot answer denies. Only an outage asks to try again.
            if isinstance(error, ZitadelAuthError) and error.temporary:
                return refusal(error)
            return refuse(403, "permission_missing", cause=error)


class ZitadelAssuranceGuard:
    def __init__(
        self, first: ZitadelGuard, parts: ZitadelGuardParts, assurance: ZitadelAssurance
    ) -> None:
        check_assurance(assurance)
        self._inner = first
        self._parts = parts
        self._assurance = assurance

    def decide(
        self, request: Request, context: ZitadelGuardContext | None = None
    ) -> ZitadelGuardResult:
        result = _current(self._inner, request, context)
        if result.kind != "proceed":
            return _browser_only(request, result)
        parts, principal = self._parts, result.principal
        if principal is not None and meets_assurance(
            self._assurance,
            acr=principal.acr,
            amr=principal.amr,
            auth_time=principal.auth_time,
            now=parts.clock.now(),
            leeway_seconds=parts.leeway_seconds,
            mfa_acr_values=parts.mfa_acr_values,
        ):
            return result
        wanted = self._assurance
        # A browser with a session gets a new login, an API client gets the challenge.
        if parts.login is not None and _browser_page(request) and result.session is not None:
            return _start_login(parts.login, request, wanted)
        values = wanted.acr or (tuple(parts.mfa_acr_values) if wanted.mfa else ())
        return refuse(
            401,
            "assurance_required",
            challenge=ZitadelChallenge(
                error="insufficient_user_authentication",
                acr_values=tuple(values),
                max_age_seconds=wanted.max_age_seconds,
            ),
        )


class ZitadelActorGuard:
    def __init__(self, first: ZitadelGuard, *, allowed: Sequence[str] = ()) -> None:
        self._inner = first
        self._allowed = tuple(allowed)

    def decide(
        self, request: Request, context: ZitadelGuardContext | None = None
    ) -> ZitadelGuardResult:
        result = _current(self._inner, request, context)
        if result.kind != "proceed":
            return _browser_only(request, result)
        principal = result.principal
        # Without a caller nothing shows that nobody acts for another person.
        passes = principal is not None and (
            principal.actor is None or principal.actor in self._allowed
        )
        return result if passes else refuse(403, "permission_missing")


class ZitadelAllGuards:
    """Every guard must proceed, in order, and all of them for one caller. A guard that
    finds another caller than an earlier one refuses with 403."""

    def __init__(self, *guards: ZitadelGuard) -> None:
        if not guards:
            raise config_invalid("guards")
        self._inner = guards[0]
        self._guards = guards

    def decide(
        self, request: Request, context: ZitadelGuardContext | None = None
    ) -> ZitadelGuardResult:
        passed = context.passed if isinstance(context, _Context) else None
        found = context if passed is not None else None
        # Only what the guards of this All found, never what a middleware put there.
        principal: ZitadelPrincipal | None = None
        session: ZitadelUserSession | None = None
        owner: object | None = found.owner if isinstance(found, _Context) else None
        headers = Headers()
        for guard in self._guards:
            source = found or context
            inner = _Context(
                source.principal if source else None,
                source.session if source else None,
                found.passed if isinstance(found, _Context) else None,
                owner,
            )
            chained = found.principal if isinstance(found, _Context) else None
            result = _on_caller(chained, guard.decide(request, inner))
            if result.kind != "proceed":
                return result
            if principal is None and result.principal is not None:
                owner = result.owner or instance_of(guard)
            principal = principal or result.principal
            session = session or result.session
            seen = dict(found.passed or {}) if isinstance(found, _Context) else {}
            if result.principal is not None:
                # Without headers, which are added once.
                seen[id(_authenticating(guard))] = ZitadelProceed(result.principal, result.session)
            if principal is not None:
                found = _Context(principal, session, seen, owner)
            for name, value in result.headers or ():
                headers.add(name, value)
        return ZitadelProceed(principal, session, headers, owner=owner)


class ZitadelGuards:
    def __init__(self, parts: ZitadelGuardParts) -> None:
        self._parts = parts

    def login(self, *, sign_in: ZitadelSignInOptions | None = None) -> ZitadelGuard:
        return ZitadelLoginGuard(self._parts, sign_in=sign_in)

    def signed_out(self, redirect_to: str = "/") -> ZitadelGuard:
        return ZitadelSignedOutGuard(self._parts, redirect_to)

    def reject(
        self,
        *,
        callers: Sequence[str] = ("user",),
        expectation: ZitadelExpectation | None = None,
        proofs: ZitadelProofRequirement | None = None,
        problem_details: bool = False,
    ) -> ZitadelGuard:
        return ZitadelRejectGuard(
            self._parts,
            callers=callers,
            expectation=expectation,
            proofs=proofs,
            problem_details=problem_details,
        )

    def role(
        self,
        role: ZitadelRole,
        *,
        team: str | None = None,
        callers: Sequence[str] | None = None,
        expectation: ZitadelExpectation | None = None,
        proofs: ZitadelProofRequirement | None = None,
        problem_details: bool = False,
    ) -> ZitadelGuard:
        first = self._first(callers, expectation, proofs, problem_details)
        return ZitadelPermissionGuard(first, self._parts.permissions, role, team=team)

    def scope(
        self,
        scope: ZitadelScope,
        *,
        callers: Sequence[str] | None = None,
        expectation: ZitadelExpectation | None = None,
        proofs: ZitadelProofRequirement | None = None,
        problem_details: bool = False,
    ) -> ZitadelGuard:
        first = self._first(callers, expectation, proofs, problem_details)
        return ZitadelPermissionGuard(first, self._parts.permissions, scope)

    def permission(
        self,
        subject: ZitadelSubject,
        object: ZitadelObjectRef | None = None,
        *,
        team: str | None = None,
        callers: Sequence[str] | None = None,
        expectation: ZitadelExpectation | None = None,
        proofs: ZitadelProofRequirement | None = None,
        problem_details: bool = False,
    ) -> ZitadelGuard:
        first = self._first(callers, expectation, proofs, problem_details)
        return ZitadelPermissionGuard(
            first, self._parts.permissions, subject, object=object, team=team
        )

    def step_up(
        self, assurance: ZitadelAssurance, first: ZitadelGuard | None = None
    ) -> ZitadelGuard:
        return ZitadelAssuranceGuard(first or self.login(), self._parts, assurance)

    def actor(self, *, allowed: Sequence[str] = ()) -> ZitadelGuard:
        return ZitadelActorGuard(self.login(), allowed=allowed)

    def _first(
        self,
        callers: Sequence[str] | None,
        expectation: ZitadelExpectation | None,
        proofs: ZitadelProofRequirement | None,
        problem_details: bool,
    ) -> ZitadelGuard:
        # With `callers` or an expectation it is an API route, which is refused, never redirected.
        if callers is None and expectation is None and proofs is None:
            # An option of an API route is never silently ignored.
            if problem_details:
                raise config_invalid("problemDetails")
            return self.login()
        return self.reject(
            callers=("user",) if callers is None else callers,
            expectation=expectation,
            proofs=proofs,
            problem_details=problem_details,
        )
