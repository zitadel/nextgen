import json

import pytest
from helpers import code_of
from mcp.types.version import SUPPORTED_PROTOCOL_VERSIONS

from zitadel_auth.policy.card import PROTOCOL_VERSIONS, ZitadelServerCard, ai_catalog, server_card
from zitadel_auth.port.transport import Request


_URL = "https://tools.example.com/mcp"


def test_DescribesTheEndpointAndNothingAboutItsTools() -> None:
    card = server_card(_URL, ZitadelServerCard(name="todos", version="1", description="Lists"))
    answer = card(Request(_URL))
    body = json.loads(answer.body)
    assert answer.headers.get("access-control-allow-origin") == "*"
    assert (body["name"], body["version"], body["description"]) == ("todos", "1", "Lists")
    assert body["remotes"][0]["type"] == "streamable-http"
    assert body["remotes"][0]["url"] == _URL and "title" not in body
    assert body["remotes"][0]["supportedProtocolVersions"] == list(PROTOCOL_VERSIONS)
    assert set(body) == {"name", "version", "description", "remotes"}


def test_NamesVersionsThatTheSDKServes() -> None:
    for version in PROTOCOL_VERSIONS:
        if version != "2026-07-28":
            assert version in SUPPORTED_PROTOCOL_VERSIONS


def test_TakesOnlyGetAndHead() -> None:
    card = server_card(_URL, ZitadelServerCard(name="todos", version="1", description="Lists"))
    assert card(Request(_URL, "POST")).status == 405


def test_ListsTheCards() -> None:
    catalog = ai_catalog([f"{_URL}/server-card"])
    assert json.loads(catalog(Request(_URL)).body)["entries"][0]["url"] == f"{_URL}/server-card"


@pytest.mark.parametrize("field", ["name", "version", "description"])
def test_NeedsAField(field: str) -> None:
    values = {"name": "todos", "version": "1", "description": "Lists"}
    values[field] = ""
    card = ZitadelServerCard(**values)
    assert code_of(lambda: server_card("https://tools.example.com/mcp", card)) == "config_invalid"
