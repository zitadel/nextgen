"""The server card and the AI catalog of an MCP server."""

from __future__ import annotations

from collections.abc import Callable, Mapping, Sequence
from dataclasses import dataclass
from typing import Any

from zitadel_auth.failure.failure import config_invalid
from zitadel_auth.internal.text import to_json
from zitadel_auth.port.transport import Headers, Request, Response

PROTOCOL_VERSIONS = ("2026-07-28", "2025-11-25", "2025-06-18")


@dataclass(frozen=True, kw_only=True)
class ZitadelServerCard:
    name: str
    version: str
    description: str
    title: str | None = None
    website_url: str | None = None
    repository: Mapping[str, str] | None = None
    icons: Sequence[Mapping[str, str]] | None = None


def _document(value: Any, kind: str) -> Callable[[Request], Response]:
    body = to_json(value).encode()

    def answer(request: Request) -> Response:
        if request.method not in ("GET", "HEAD"):
            return Response(405, Headers({"allow": "GET, HEAD"}))
        headers = Headers(
            {
                "content-type": kind,
                "access-control-allow-origin": "*",
                "cache-control": "public, max-age=3600",
            }
        )
        return Response(200, headers, b"" if request.method == "HEAD" else body)

    return answer


def server_card(url: str, card: ZitadelServerCard) -> Callable[[Request], Response]:
    if not card.name or not card.version or not card.description:
        raise config_invalid("serverCard")
    fields = {
        "name": card.name,
        "version": card.version,
        "description": card.description,
        "title": card.title,
        "websiteUrl": card.website_url,
        "repository": None if card.repository is None else dict(card.repository),
        "icons": None if card.icons is None else [dict(i) for i in card.icons],
        "remotes": [
            {
                "type": "streamable-http",
                "url": str(url),
                "supportedProtocolVersions": list(PROTOCOL_VERSIONS),
            }
        ],
    }
    return _document({k: v for k, v in fields.items() if v is not None}, "application/json")


def ai_catalog(cards: Sequence[str]) -> Callable[[Request], Response]:
    entries = [
        {"identifier": href, "mediaType": "application/mcp-server-card+json", "url": href}
        for href in cards
    ]
    return _document({"specVersion": "1.0", "entries": entries}, "application/ai-catalog+json")
