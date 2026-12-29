"""The COAZ mappings of MCP: which AuthZEN question a call asks."""

from __future__ import annotations

import re
from collections.abc import Mapping, Sequence
from typing import Any

from zitadel_auth.authzen.authzen import ZitadelEntity, ZitadelEvaluation
from zitadel_auth.authzen.expression import ZitadelCelSubset, ZitadelExpressionEvaluator
from zitadel_auth.dialect.dialect import ZitadelPrincipal
from zitadel_auth.failure.failure import config_invalid
from zitadel_auth.internal.text import to_json
from zitadel_auth.port.transport import Headers, Response

COAZ_KEY = "net.openid.authzen/coaz-mcp"
_MEMBERS = ("subject", "action", "resource", "context")
_EXPRESSION = re.compile(r"(\$\$.*|\$(token|params)((\.\??[A-Za-z_][A-Za-z0-9_]*)+)|[^$].*|)", re.S)
_CEL_SUBSET = ZitadelCelSubset()


_EXACT = 2**53


def record(value: Any) -> dict[str, Any]:
    return value if isinstance(value, dict) else {}


def needs_decision(method: Any) -> bool:
    return (
        isinstance(method, str)
        and method not in ("initialize", "ping", "server/discover")
        and not method.startswith("notifications/")
    )


def _check_values(value: Any) -> None:
    if isinstance(value, str):
        if not _EXPRESSION.fullmatch(value):
            raise config_invalid("coaz")
    elif isinstance(value, Mapping):
        for one in value.values():
            _check_values(one)
    elif isinstance(value, list):
        for one in value:
            _check_values(one)


def check_coaz(evaluation: Mapping[str, Any]) -> None:
    subject = evaluation.get("subject")
    texts = [
        record(evaluation.get("action")).get("name"),
        record(evaluation.get("resource")).get("type"),
        record(evaluation.get("resource")).get("id"),
    ]
    if (
        any(not isinstance(one, str) for one in texts)
        or any(key not in _MEMBERS for key in evaluation)
        or (subject is not None and record(subject).get("id") != "$token.sub")
    ):
        raise config_invalid("coaz")
    _check_values(evaluation)


def coaz_questions(mapping: Any) -> list[dict[str, Any]]:
    """The evaluations of a mapping, with the shared members applied."""
    top = record(mapping)
    shared = {k: v for k, v in top.items() if k not in ("evaluation", "evaluations")}
    evaluation, evaluations = top.get("evaluation"), top.get("evaluations")
    listed: list[Any]
    if evaluation is not None and len(top) == 1:
        listed = [evaluation]
    elif (
        evaluation is None
        and isinstance(evaluations, list)
        and evaluations
        and all(record(one).get("subject") is None for one in evaluations)
    ):
        listed = [{**shared, **record(one)} for one in evaluations]
    else:
        raise config_invalid("coaz")
    for one in listed:
        check_coaz(record(one))
    return listed


def fill_coaz(
    evaluation: Mapping[str, Any],
    input: Mapping[str, Any],
    evaluator: ZitadelExpressionEvaluator = _CEL_SUBSET,
) -> ZitadelEvaluation:
    check_coaz(evaluation)

    def text(expression: str) -> str:
        found = evaluator.evaluate(expression, input)
        value = found.value
        if not found.present or isinstance(value, bool):
            raise config_invalid("coaz")
        if isinstance(value, str) and value:
            return value
        # Another reader of the message could take any other number for another ID.
        if isinstance(value, int | float) and abs(value) < _EXACT and value == int(value):
            return str(int(value))
        raise config_invalid("coaz")

    def fill(value: Any) -> tuple[bool, Any]:
        if isinstance(value, str):
            if not value.startswith("$"):
                return True, value
            found = evaluator.evaluate(value, input)
            return found.present, found.value
        if isinstance(value, list):
            return True, [item for present, item in map(fill, value) if present]
        if isinstance(value, Mapping):
            filled = {name: fill(item) for name, item in value.items()}
            return True, {name: item for name, (present, item) in filled.items() if present}
        return True, value

    subject = record(evaluation.get("subject"))
    return ZitadelEvaluation(
        ZitadelEntity(subject.get("type") or "identity", text("$token.sub")),
        text(evaluation["action"]["name"]),
        ZitadelEntity(text(evaluation["resource"]["type"]), text(evaluation["resource"]["id"])),
        fill(evaluation.get("context") or {})[1],
    )


def questions_of(
    *,
    principal: ZitadelPrincipal,
    message: Mapping[str, Any],
    mappings: Sequence[Any],
    audiences: Sequence[str],
    evaluator: ZitadelExpressionEvaluator | None = None,
) -> list[ZitadelEvaluation] | None:
    """The questions of one message, or None for a method without one."""
    params = record(message.get("params"))
    if mappings:
        values = {"token": principal.claims, "params": params}
        return [
            fill_coaz(one, values, evaluator or _CEL_SUBSET)
            for mapping in mappings
            for one in coaz_questions(mapping)
        ]
    aud = principal.claims.get("aud")
    listed = aud if isinstance(aud, list) else [aud]
    server = (
        aud
        if isinstance(aud, str)
        else next((one for one in audiences if one in listed), audiences[0])
    )
    method = str(message.get("method"))
    agent = principal.client_id

    def question(
        kind: str, id: Any, context: Mapping[str, Any] | None = None
    ) -> list[ZitadelEvaluation]:
        values = {} if agent is None else {"agent": str(agent)}
        return [
            ZitadelEvaluation(
                ZitadelEntity("identity", str(principal.id)),
                method,
                ZitadelEntity(kind, "" if id is None else str(id)),
                {**values, **(context or {})},
            )
        ]

    ref = record(params.get("ref"))
    match method:
        case (
            "tools/list"
            | "resources/list"
            | "resources/templates/list"
            | "prompts/list"
            | "tasks/list"
        ):
            return question("mcp_server", server)
        case "logging/setLevel":
            return question("mcp_server", server, {"level": params.get("level")})
        case "tools/call":
            return question("tool", params.get("name"))
        case "prompts/get":
            return question("prompt", params.get("name"))
        case "resources/read" | "resources/subscribe" | "resources/unsubscribe":
            return question("resource", params.get("uri"))
        case "completion/complete":
            if ref.get("type") == "ref/prompt":
                return question("prompt", ref.get("name"))
            return question("resource", ref.get("uri"))
        case "tasks/get" | "tasks/result" | "tasks/cancel":
            return question("task", params.get("taskId"))
        case "subscriptions/listen":
            found = params.get("notifications")
            return question(
                "mcp_server", server, None if found is None else {"notifications": found}
            )
    return None


def coaz_error(id: Any, code: int) -> Response:
    text = "config_invalid" if code == -32602 else "permission_missing"
    body = {"jsonrpc": "2.0", "id": id, "error": {"code": code, "message": text}}
    return Response(200, Headers({"content-type": "application/json"}), to_json(body).encode())


ZitadelCoazMapping = Mapping[str, Any]
ZitadelCoazEvaluation = Mapping[str, Any]
ZitadelCoazResource = ZitadelEntity
ZitadelCoazInput = Mapping[str, Any]
__all__ = [
    "COAZ_KEY",
    "check_coaz",
    "coaz_error",
    "coaz_questions",
    "fill_coaz",
    "needs_decision",
    "questions_of",
]
