"""A question that the user answers on a page of the application (MCP URL elicitation)."""

from __future__ import annotations

import hashlib
import json
import math
import re
from collections.abc import Callable, Mapping
from dataclasses import dataclass
from typing import Any
from urllib.parse import parse_qsl, urlencode, urljoin, urlsplit, urlunsplit

from zitadel_auth.authorize.authorize import random_value
from zitadel_auth.credential.sealer import ZitadelSealer
from zitadel_auth.failure.failure import ZitadelAuthError, config_invalid
from zitadel_auth.internal.text import origin, to_json
from zitadel_auth.port.transport import Request
from zitadel_auth.proof.dpop import carries_token

_DEFAULT_SECONDS = 600
_MAXIMUM_SECONDS = 3600


@dataclass(frozen=True)
class ZitadelUrlQuestion:
    path: str
    message: str
    ttl_seconds: int = _DEFAULT_SECONDS


@dataclass(frozen=True)
class ZitadelQuestionResult:
    """What the tool returns when the user has not answered: ``result`` is the MCP result."""

    result: dict[str, Any]


@dataclass(frozen=True)
class ZitadelUrlQuestionState:
    answered: bool
    result: dict[str, Any] | None = None


@dataclass(frozen=True)
class ZitadelToolCall:
    name: Any
    arguments: Any


@dataclass(frozen=True)
class ZitadelToolContext:
    """The call that asks: the principal, the tool call, and whether the client opens links."""

    principal: Any
    call: ZitadelToolCall | None
    opens_links: bool = False


@dataclass(frozen=True)
class ZitadelUrlAnswer:
    complete: Callable[[], None]


class ZitadelUrlQuestions:
    def __init__(self, auth: Any, resource_url: str) -> None:
        self._auth = auth
        self._origin = origin(resource_url)

    def _sealer(self) -> ZitadelSealer:
        secrets = self._auth.config.secrets
        if not secrets:
            raise config_invalid("secrets")
        return ZitadelSealer(secrets)

    def ask(
        self, context: ZitadelToolContext, question: ZitadelUrlQuestion
    ) -> ZitadelUrlQuestionState:
        principal, call = context.principal, context.call
        if principal is None or call is None:
            raise ZitadelAuthError("login_required")
        path, message, ttl = question.path, question.message, question.ttl_seconds
        page = urlsplit(urljoin(f"{self._origin}/", path))
        if (
            not message
            or not 0 < ttl <= _MAXIMUM_SECONDS
            or not re.match(r"/(?![/\\])", path)
            or "\\" in path
            or re.search(r"[\x00-\x1f]", path)
            or origin(page.geturl()) != self._origin
        ):
            raise config_invalid("question")
        sealer = self._sealer()
        bound = to_json(
            json.loads(
                json.dumps(
                    [self._auth.config.issuer, str(principal.id), call.name, call.arguments, path],
                    sort_keys=True,
                )
            )
        )
        digest = hashlib.sha256(bound.encode("utf-8", "surrogatepass")).hexdigest()
        key = f"zitadel:mcp:question:{digest}"
        cache, clock = self._auth.services.cache, self._auth.services.clock
        answer = cache.get(f"{key}:answered")
        if answer is not None and cache.add_if_absent(f"{key}:used:{answer}", _MAXIMUM_SECONDS):
            return ZitadelUrlQuestionState(True)
        value = {"key": key, "user": str(principal.id), "expires": math.floor(clock.now() + ttl)}
        query = [(k, v) for k, v in parse_qsl(page.query) if k != "question"]
        query.append(("question", sealer.seal("mcp-question", to_json(value))))
        href = urlunsplit(page._replace(query=urlencode(query)))
        if not context.opens_links:
            text = f"{message}\n{href}\nThen try again."
            return ZitadelUrlQuestionState(
                False, {"content": [{"type": "text", "text": text}], "isError": True}
            )
        short = digest[:32]
        params = {"mode": "url", "message": message, "url": href, "elicitationId": short}
        return ZitadelUrlQuestionState(
            False,
            {
                "resultType": "input_required",
                "inputRequests": {"url": {"method": "elicitation/create", "params": params}},
                "requestState": short,
            },
        )

    def consent(
        self, context: ZitadelToolContext, error: ZitadelAuthError
    ) -> ZitadelUrlQuestionState:
        """Offers the consent page of a consent_required error. The link is never fetched, and
        only an https link on the login server or on a listed origin is offered."""
        link = error.consent_url
        if link is None:
            raise error
        parts = urlsplit(link)
        allowed = {origin(self._auth.config.issuer)}
        allowed.update(origin(one) for one in self._auth.options.consent_origins)
        if (
            parts.scheme != "https"
            or not parts.hostname
            or "@" in parts.netloc
            or origin(link) not in allowed
        ):
            raise error
        if not context.opens_links:
            text = "Consent is needed. Give your consent in the login, then try again."
            return ZitadelUrlQuestionState(
                False, {"content": [{"type": "text", "text": text}], "isError": True}
            )
        digest = hashlib.sha256(link.encode()).hexdigest()[:32]
        params = {
            "mode": "url",
            "message": "Give your consent to continue.",
            "url": link,
            "elicitationId": digest,
        }
        return ZitadelUrlQuestionState(
            False,
            {
                "resultType": "input_required",
                "inputRequests": {"url": {"method": "elicitation/create", "params": params}},
                "requestState": digest,
            },
        )

    def answer(self, request: Request) -> ZitadelUrlAnswer:
        sealed = next(iter(request.query.get("question", [])), None)
        plain = self._sealer().open("mcp-question", sealed) if sealed else None
        if plain is None:
            raise ZitadelAuthError("callback_invalid")
        question: Mapping[str, Any] = json.loads(plain)
        cache, clock = self._auth.services.cache, self._auth.services.clock

        def left() -> int:
            return int(math.ceil(question["expires"] - clock.now()))

        if left() <= 0:
            raise ZitadelAuthError("callback_invalid")
        session = None if carries_token(request) else self._auth.sessions.load(request)
        if session is None:
            raise ZitadelAuthError("login_required")
        if session.user_id != question["user"]:
            raise ZitadelAuthError("permission_missing")

        def complete() -> None:
            if left() <= 0:
                raise ZitadelAuthError("callback_invalid")
            cache.put(
                f"{question['key']}:answered", random_value(self._auth.services.random), left()
            )

        return ZitadelUrlAnswer(complete)
