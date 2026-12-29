"""Lists show only what the caller can call."""

from __future__ import annotations

import codecs
import json
import logging
import re
from collections.abc import Callable, Iterator, Sequence
from dataclasses import dataclass, field
from typing import Any, Protocol

from zitadel_auth.authzen.authzen import ZitadelCoazEvaluator, ZitadelEvaluation
from zitadel_auth.dialect.dialect import ZitadelPrincipal
from zitadel_auth.failure.failure import ZitadelAuthError
from zitadel_auth.internal.text import to_json
from zitadel_auth.policy.coaz import COAZ_KEY, coaz_error, record
from zitadel_auth.policy.message import LISTINGS
from zitadel_auth.policy.policy import ACCESS_KEY, parse_policy
from zitadel_auth.port.transport import Response, Stream

MAX_PAGES = 100
_log = logging.getLogger("zitadel_auth")


def warn(error: BaseException) -> None:
    _log.warning("zitadel_auth: %s", getattr(error, "code", "unknown"))


@dataclass
class Entry:
    match: Callable[[str], bool]
    meta: Any
    address: str | None = None
    names: Sequence[str] = ()


@dataclass
class Rules:
    tools: list[Entry] = field(default_factory=list)
    prompts: list[Entry] = field(default_factory=list)
    resources: list[Entry] = field(default_factory=list)

    def of(self, name: str) -> list[Entry]:
        found: list[Entry] = getattr(self, name)
        return found


@dataclass(frozen=True)
class Context:
    session: str
    version: str | None


@dataclass
class Asked:
    listing: tuple[str, str, str, str | None] | None
    principal: ZitadelPrincipal | None
    list_as: Any
    context: Context | None
    id: Any


class ListSource(Protocol):
    coaz: ZitadelCoazEvaluator | None
    visible_to_everyone: bool | None

    def changed(self) -> None: ...

    def load(self, as_: Any, context: Context | None) -> Rules: ...

    def call(
        self, method: str, params: dict[str, Any], as_: Any, context: Context | None
    ) -> dict[str, Any]: ...

    def may_call(self, meta: Any, principal: ZitadelPrincipal | None, list_name: str) -> bool: ...

    def questions_of(
        self, principal: ZitadelPrincipal, message: dict[str, Any], mappings: Sequence[Any]
    ) -> list[ZitadelEvaluation] | None: ...


class ListFilter:
    def __init__(self, endpoint: ListSource) -> None:
        self._endpoint = endpoint

    def filtered(self, response: Response, asked: Asked) -> Response:
        if not response.ok or not (response.body or response.stream):
            return response
        kind = (response.headers.get("content-type") or "").split(";")[0].strip().lower()
        headers = response.headers.copy()
        headers.delete("content-length")
        if response.stream is not None:
            return Response(response.status, headers, stream=self._events(response.stream, asked))
        if kind == "text/event-stream":
            text = response.body.decode("utf-8", "replace")
            parts = re.sub(r"\r\n?", "\n", text).split("\n\n")
            last = parts.pop()
            out = "".join(f"{self._event(part, asked)}\n\n" for part in parts)
            if last:
                out += self._event(last, asked)
            return Response(response.status, headers, out.encode())
        if kind != "application/json":
            if asked.listing is None:
                return response
            return coaz_error(asked.id, -32603)
        text = response.body.decode("utf-8", "replace")
        answer = self._message(text, asked, text)
        return Response(response.status, headers, (text if answer is None else answer).encode())

    def _events(self, source: Stream, asked: Asked) -> Stream:
        """Filters a stream event by event, so that one that stays open still flows."""
        lists = self

        class Filtered(Stream):
            def __iter__(self) -> Iterator[bytes]:
                text = ""
                decoder = codecs.getincrementaldecoder("utf-8")("replace")
                for chunk in source:
                    text += decoder.decode(chunk)
                    held = "\r" if text.endswith("\r") else ""
                    parts = re.sub(r"\r\n?", "\n", text.removesuffix(held)).split("\n\n")
                    text = parts.pop() + held
                    for part in parts:
                        yield f"{lists._event(part, asked)}\n\n".encode()
                if text and not self._closed.is_set():
                    yield lists._event(text, asked).encode()
                self.close()

        out = Filtered(source.close)
        source.on_close(out.close)
        return out

    def _event(self, text: str, asked: Asked) -> str:
        lines = text.split("\n")

        def is_data(line: str) -> bool:
            return line == "data" or line.startswith("data:")

        data = "\n".join(line[5:].removeprefix(" ") for line in lines if is_data(line))
        if not data.strip():
            return text
        out = self._message(data, asked, None)
        if out == data:
            return text
        kept = [line for line in lines if not is_data(line)]
        return "\n".join([*kept, *([] if out is None else [f"data: {out}"])])

    def _message(self, text: str, asked: Asked, unreadable: str | None) -> str | None:
        listing, principal = asked.listing, asked.principal
        id = asked.id
        try:
            try:
                parsed = json.loads(text)
            except ValueError:
                if listing is None:
                    return unreadable
                raise
            if isinstance(parsed, list):
                raise ZitadelAuthError("server_unavailable")
            message = record(parsed)
            if re.fullmatch(
                r"notifications/(tools|prompts|resources)/list_changed",
                str(message.get("method")),
            ):
                self._endpoint.changed()
            if "result" not in message and (
                isinstance(message.get("method"), str) or "error" in message
            ):
                return text
            id = message["id"] if message.get("id") is not None else id
            result = record(message.get("result"))
            if listing is not None and not isinstance(result.get(listing[0]), list):
                raise ZitadelAuthError("server_unavailable")
            found = [
                (method, one)
                for method, one in LISTINGS.items()
                if isinstance(result.get(one[0]), list)
            ]
            if not found:
                return text
            out = dict(result)
            out.pop("nextCursor", None)
            if "cacheScope" in result:
                out["cacheScope"] = "private"
            for list_method, (name_of_field, list_name, key, method) in found:
                rules = (
                    self._endpoint.load(asked.list_as, asked.context)
                    if name_of_field == "resources"
                    else None
                )
                items = list(result[name_of_field])
                if len(found) == 1:
                    items += self._rest(list_method, asked, name_of_field, result.get("nextCursor"))
                kept = []
                for item in items:
                    one = record(item)
                    name = str(one.get(key))
                    metas = (
                        [one.get("_meta")]
                        if rules is None
                        else [e.meta for e in rules.of(list_name) if e.match(name)]
                    )
                    if self._is_for_everyone(metas) or (
                        metas
                        and all(
                            self._endpoint.may_call(meta, principal, list_name)
                            or self._is_unguarded(meta, principal)
                            for meta in metas
                        )
                        and (
                            principal is None
                            or method is None
                            or self._allows(principal, method, name, metas)
                        )
                    ):
                        kept.append(item)
                out[name_of_field] = kept
            return to_json({**message, "result": out})
        except Exception as error:
            warn(error)
            return coaz_error(id, -32603).body.decode()

    def _rest(self, method: str, asked: Asked, name: str, cursor: Any) -> list[Any]:
        items: list[Any] = []
        page = 0
        while cursor is not None:
            if page == MAX_PAGES:
                raise ZitadelAuthError("server_unavailable")
            page += 1
            result = self._endpoint.call(method, {"cursor": cursor}, asked.list_as, asked.context)
            if not isinstance(result.get(name), list):
                raise ZitadelAuthError("server_unavailable")
            items += result[name]
            cursor = result.get("nextCursor")
        return items

    def _allows(
        self, principal: ZitadelPrincipal, method: str, name: str, metas: Sequence[Any]
    ) -> bool:
        coaz = self._endpoint.coaz
        mappings = [m for m in (record(meta).get(COAZ_KEY) for meta in metas) if m is not None]
        # A mapping of the arguments can only be asked at the call.
        if coaz is None or "params.arguments" in to_json(mappings):
            return True
        try:
            params = {"uri": name} if method == "resources/read" else {"name": name}
            questions = self._endpoint.questions_of(
                principal, {"method": method, "params": params}, mappings
            )
        except ZitadelAuthError as error:
            if error.code != "config_invalid":
                raise
            return False
        if questions is None:
            return False
        answers = coaz.evaluate(questions)
        return len(answers) == len(questions) and all(a.allowed for a in answers)

    def _is_for_everyone(self, metas: Sequence[Any]) -> bool:
        everyone = self._endpoint.visible_to_everyone or False
        if self._endpoint.coaz is None and any(
            record(meta).get(COAZ_KEY) is not None for meta in metas
        ):
            return False
        try:
            rules = [
                parse_policy(record(meta)[ACCESS_KEY])
                for meta in metas
                if ACCESS_KEY in record(meta)
            ]
        except ZitadelAuthError:
            return False
        if not rules:
            return everyone
        return all(
            everyone if a.visible_to_everyone is None else a.visible_to_everyone for a in rules
        )

    def _is_unguarded(self, meta: Any, principal: ZitadelPrincipal | None) -> bool:
        one = record(meta)
        return principal is None and one.get(COAZ_KEY) is None and ACCESS_KEY not in one
