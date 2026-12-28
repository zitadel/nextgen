"""An API that accepts access tokens, and its protected resource metadata (RFC 9728)."""

from __future__ import annotations

from collections.abc import Sequence
from typing import Any
from urllib.parse import urlsplit

from zitadel_auth.credential.token import ZitadelAccessToken
from zitadel_auth.dialect.dialect import (
    ZitadelExpectation,
    ZitadelPrincipal,
    ZitadelTokenVerifier,
    check_expectation,
)
from zitadel_auth.failure.failure import ZitadelAuthError, config_invalid
from zitadel_auth.guard.guard import (
    ZitadelGuard,
    ZitadelGuardContext,
    ZitadelGuardResult,
    ZitadelProceed,
    refusal,
    refuse,
)
from zitadel_auth.identifier.identifier import ZitadelResourceUrl, ZitadelRole, ZitadelScope
from zitadel_auth.internal.text import origin, to_json
from zitadel_auth.port.web import Headers, Request, Response
from zitadel_auth.proof.dpop import (
    allows_bearer,
    binding_challenges,
    check_binding,
    read_token,
    scheme_checker,
)
from zitadel_auth.proof.signature import ZitadelProofChecker


class ZitadelResourceDocument:
    def __init__(
        self,
        *,
        resource: str,
        issuers: Sequence[str],
        scopes: Sequence[ZitadelScope] = (),
        proofs: Sequence[ZitadelProofChecker] = (),
    ) -> None:
        parts = urlsplit(resource)
        path = "" if parts.path in ("", "/") else parts.path
        self.url = f"{origin(resource)}/.well-known/oauth-protected-resource{path}"
        dpop = scheme_checker(proofs)
        fields: dict[str, Any] = {
            "resource": str(resource),
            "authorization_servers": [str(one) for one in issuers],
        }
        if scopes:
            fields["scopes_supported"] = [str(s) for s in scopes]
        fields["bearer_methods_supported"] = ["header"]
        if dpop:
            fields["dpop_signing_alg_values_supported"] = [str(a) for a in dpop.algorithms]
            if not allows_bearer(proofs):
                fields["dpop_bound_access_tokens_required"] = True
        self._fields = fields

    def to_dict(self) -> dict[str, Any]:
        return dict(self._fields)

    def to_response(self) -> Response:
        headers = Headers({"content-type": "application/json", "access-control-allow-origin": "*"})
        return Response(200, headers, to_json(self._fields).encode())


class _ResourceGuard:
    name = "resource"

    def __init__(self, resource: ZitadelProtectedResource) -> None:
        self._resource = resource

    def decide(
        self, request: Request, context: ZitadelGuardContext | None = None
    ) -> ZitadelGuardResult:
        return self._resource._decide(request)


class ZitadelProtectedResource:
    def __init__(
        self,
        address: str,
        *,
        issuer: str,
        verifier: ZitadelTokenVerifier,
        audiences: Sequence[str] = (),
        token_type: str | None = None,
        scopes: Sequence[ZitadelScope] = (),
        roles: Sequence[ZitadelRole] = (),
        callers: Sequence[str] = ("user",),
        proofs: Sequence[ZitadelProofChecker] = (),
        problem_details: bool = False,
    ) -> None:
        address = ZitadelResourceUrl.from_string(str(address))
        self.expectation = ZitadelExpectation(
            issuer=issuer,
            audiences=tuple(str(a) for a in audiences) or (str(address),),
            token_type=token_type,
        )
        check_expectation(self.expectation)
        if not callers:
            raise config_invalid("callers")
        self.document = ZitadelResourceDocument(
            resource=address, issuers=[issuer], scopes=scopes, proofs=proofs
        )
        self._address = str(address)
        self._verifier = verifier
        self._scopes = tuple(scopes)
        self._roles = tuple(roles)
        self._callers = tuple(callers)
        self._proofs = tuple(proofs)
        self._problem_details = problem_details
        self._guard = _ResourceGuard(self)

    def guard(self) -> ZitadelGuard:
        return self._guard

    def verify(
        self, token: ZitadelAccessToken, want: ZitadelExpectation | None = None
    ) -> ZitadelPrincipal:
        """Checks a token for this resource, or for another expectation."""
        return self._verifier.verify(token, want or self.expectation)

    def _decide(self, request: Request) -> ZitadelGuardResult:
        problem = self._problem_details
        sent = read_token(request)

        def challenges(**values: Any) -> Any:
            fields = {**values, "resource_metadata": self.document.url}
            return binding_challenges(fields, sent.scheme, self._proofs)

        scope = tuple(str(s) for s in self._scopes)
        needed: dict[str, Any] = {"scope": scope} if scope else {}
        if sent.invalid:
            return refuse(
                400,
                "token_invalid",
                challenge=challenges(error="invalid_request"),
                problem_details=problem,
            )
        if sent.token is None:
            return refuse(
                401, "login_required", challenge=challenges(**needed), problem_details=problem
            )

        def rejected(
            code: str,
            error: str,
            headers: Headers | None = None,
            cause: BaseException | None = None,
        ) -> ZitadelGuardResult:
            return refuse(
                401,
                code,
                challenge=challenges(**needed, error=error),
                headers=headers,
                problem_details=problem,
                cause=cause,
            )

        try:
            principal = self._verifier.verify(ZitadelAccessToken(sent.token), self.expectation)
        except ZitadelAuthError as error:
            result = refusal(error, problem)
            if result.status == 401:
                return rejected(result.code, "invalid_token", cause=error)
            return result
        headers, refused = check_binding(
            request, self._address, sent.scheme, principal.claims, self._proofs
        )
        if refused is not None:
            if refused.status == 503 and refused.cause is not None:
                return refusal(refused.cause, problem)
            return rejected(refused.code, refused.name, headers, refused.cause)

        def missing(challenge: Any = None) -> ZitadelGuardResult:
            return refuse(
                403,
                "permission_missing",
                challenge=challenge,
                headers=headers,
                problem_details=problem,
            )

        if principal.kind not in self._callers:
            return missing()
        if not all(principal.has_scope(s) for s in self._scopes):
            return missing(challenges(error="insufficient_scope", scope=scope))
        if self._roles and not any(principal.holds(r) for r in self._roles):
            return missing()
        return ZitadelProceed(principal, headers=headers)
