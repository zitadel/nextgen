"""The AuthZEN policy decision point, with OpenFGA ID encoding."""

from __future__ import annotations

import re
from collections.abc import Callable, Mapping, Sequence
from dataclasses import dataclass, field
from typing import Any, Protocol
from urllib.parse import quote, urlsplit, urlunsplit

from zitadel_auth.failure.failure import ZitadelAuthError, config_invalid
from zitadel_auth.internal.text import is_secure_url, origin, parse_json, to_json
from zitadel_auth.permission.permission import (
    ZitadelAction,
    ZitadelAnswer,
    ZitadelQuestion,
)
from zitadel_auth.port.transport import Headers, Request, Response, Transport
from zitadel_auth.token.client import ZitadelAuthorizedClient
from zitadel_auth.token.token import ZitadelTokenSource

ZitadelIdEncoding = str
"""How an ID is written: "none" or "openfga"."""


@dataclass(frozen=True)
class ZitadelEntity:
    type: str
    id: str


@dataclass(frozen=True)
class ZitadelEvaluation:
    subject: ZitadelEntity
    action: str
    resource: ZitadelEntity
    context: Mapping[str, Any] = field(default_factory=dict)


class ZitadelCoazEvaluator(Protocol):
    def evaluate(self, questions: Sequence[ZitadelEvaluation]) -> Sequence[ZitadelAnswer]: ...


@dataclass(frozen=True, kw_only=True)
class ZitadelAuthZenConfig:
    """``id_encoding`` is "none" or "openfga"."""

    endpoint: str | None = None
    token_source: ZitadelTokenSource | None = None
    max_evaluations: int = 20
    id_encoding: ZitadelIdEncoding = "none"
    timeout: float | None = None


@dataclass(frozen=True, kw_only=True)
class ZitadelAuthZenSource:
    issuer: str
    transport: Transport
    timeout: float
    service_token_source: Callable[[], ZitadelTokenSource] | None = None


def _is_endpoint(value: Any) -> bool:
    if not isinstance(value, str) or not is_secure_url(value):
        return False
    parts = urlsplit(value)
    return not parts.username and not parts.password


_ANSWER_LIMIT = 1 << 20
# The white space of JavaScript, so that every library writes one ID in one way.
_OPENFGA = re.compile(
    "[:#@%\\t\\n\\v\\f\\r \\u00a0\\u1680\\u2000-\\u200a\\u2028\\u2029\\u202f\\u205f\\u3000\\ufeff]"
)


def _answer(value: Any) -> ZitadelAnswer:
    decision = value.get("decision") if isinstance(value, dict) else None
    if not isinstance(decision, bool):
        raise ZitadelAuthError("server_unavailable")
    return ZitadelAnswer(decision)


def _configuration_url(identifier: str) -> str:
    parts = urlsplit(identifier)
    path = f"/.well-known/authzen-configuration{parts.path.removesuffix('/')}"
    return urlunsplit(parts._replace(path=path))


class ZitadelAuthZenDecider:
    """Decides actions on objects, and the COAZ evaluations of an MCP server."""

    answers: tuple[str, ...] = ("action",)

    def __init__(self, auth: Any, config: ZitadelAuthZenConfig | None = None) -> None:
        config = config or ZitadelAuthZenConfig()
        if config.endpoint is not None and not _is_endpoint(config.endpoint):
            raise config_invalid("endpoint")
        if not config.max_evaluations >= 1:
            raise config_invalid("maxEvaluations")
        if not isinstance(auth, ZitadelAuthZenSource):
            found = auth
            auth = ZitadelAuthZenSource(
                issuer=found.issuer,
                transport=found.services.transport,
                timeout=found.services.timeout,
                service_token_source=lambda: found.service_token_source(),
            )
        self._source: ZitadelAuthZenSource = auth
        self._config = config
        self._endpoints: tuple[str, str | None] | None = None

    def decide(self, questions: Sequence[ZitadelQuestion]) -> list[ZitadelAnswer]:
        evaluations = []
        for question in questions:
            if not isinstance(question.subject, ZitadelAction) or question.object is None:
                raise config_invalid("decider")
            evaluations.append(
                ZitadelEvaluation(
                    ZitadelEntity("identity", str(question.principal.id)),
                    question.subject.value,
                    ZitadelEntity(question.object.type, question.object.id),
                    {} if question.team is None else {"team": str(question.team)},
                )
            )
        return self.evaluate_all(evaluations)

    def evaluate(self, questions: Sequence[ZitadelEvaluation]) -> list[ZitadelAnswer]:
        return self._ask("deny_on_first_deny", questions)

    def evaluate_all(self, questions: Sequence[ZitadelEvaluation]) -> list[ZitadelAnswer]:
        return self._ask("execute_all", questions)

    def _ask(self, semantic: str, questions: Sequence[ZitadelEvaluation]) -> list[ZitadelAnswer]:
        if not questions:
            return []
        if len(questions) > self._config.max_evaluations:
            raise config_invalid("maxEvaluations")
        evaluations = [
            {
                "subject": self._entity(q.subject),
                "action": {"name": q.action},
                "resource": self._entity(q.resource),
                "context": dict(q.context),
            }
            for q in questions
        ]
        single, many = self._find()
        if len(evaluations) > 1 and many is not None:
            body = self._call(
                many,
                {"evaluations": evaluations, "options": {"evaluations_semantic": semantic}},
                optional=True,
            )
            if body is not None:
                listed = body.get("evaluations")
                found = [_answer(one) for one in listed] if isinstance(listed, list) else []
                stopped = semantic == "deny_on_first_deny" and bool(found) and not found[-1].allowed
                if len(found) > len(questions) or (len(found) < len(questions) and not stopped):
                    raise ZitadelAuthError("server_unavailable")
                return found + [ZitadelAnswer(False)] * (len(questions) - len(found))
        return [_answer(self._call(single, one)) for one in evaluations]

    def _entity(self, entity: ZitadelEntity) -> dict[str, str]:
        return {"type": self._encode(entity.type), "id": self._encode(entity.id)}

    def _encode(self, value: str) -> str:
        if self._config.id_encoding != "openfga":
            return value
        return _OPENFGA.sub(lambda m: quote(m[0], safe=""), value)

    def _find(self) -> tuple[str, str | None]:
        given = self._config.endpoint
        if given is not None:
            base = given.removesuffix("/")
            return f"{base}/access/v1/evaluation", f"{base}/access/v1/evaluations"
        if self._endpoints is not None:
            return self._endpoints
        issuer = str(self._source.issuer)
        document = self._call(_configuration_url(issuer), None)
        assert document is not None
        point = document.get("policy_decision_point")
        single = document.get("access_evaluation_endpoint")
        many = document.get("access_evaluations_endpoint")
        if not isinstance(point, str) or point.removesuffix("/") != issuer.removesuffix("/"):
            raise config_invalid("policy_decision_point")
        if not _is_endpoint(single) or not (many is None or _is_endpoint(many)):
            raise config_invalid("authzen configuration")
        self._endpoints = (str(single), many)
        return self._endpoints

    def _call(self, url: str, body: Any, *, optional: bool = False) -> dict[str, Any] | None:
        headers = Headers({"accept": "application/json"})
        source = self._config.token_source
        if source is None and self._source.service_token_source is not None:
            source = self._source.service_token_source()
        bound = body is not None and source is not None and hasattr(source.proof, "thumbprint")
        if body is not None:
            if source is not None and not bound:
                headers.set("authorization", f"Bearer {source.token().reveal()}")
            headers.set("content-type", "application/json")
        timeout = self._config.timeout or self._source.timeout
        request = Request(
            url,
            "GET" if body is None else "POST",
            headers,
            b"" if body is None else to_json(body).encode(),
        )
        value = None
        try:
            response: Response
            if bound and source is not None:
                client = ZitadelAuthorizedClient(
                    source,
                    proof=source.proof,
                    origins=[origin(url)],
                    transport=self._source.transport,
                    timeout=timeout,
                )
                response = client.send(request)
            else:
                response = self._source.transport(request, timeout)
            # A redirect is never followed: it could leak the token.
            if 300 <= response.status < 400:
                raise ZitadelAuthError("server_unavailable")
            if response.status == 200:
                if len(response.body) > _ANSWER_LIMIT:
                    raise ZitadelAuthError("server_unavailable")
                value = parse_json(response.body)
        except ZitadelAuthError:
            raise
        except Exception as cause:
            raise ZitadelAuthError("server_unavailable", cause=cause) from cause
        if optional and response.status == 404:
            return None
        if not isinstance(value, dict):
            code = "server_unavailable" if response.status >= 500 else "server_refused"
            raise ZitadelAuthError(code)
        return value
