import json

from zitadel_auth.policy.card import ZitadelServerCard, ai_catalog, server_card
from zitadel_auth.port.transport import Request


def test_ServerCardAndCatalog() -> None:
    url = "https://tools.example.com/mcp"
    card = server_card(url, ZitadelServerCard(name="todos", version="1", description="Lists"))
    body = json.loads(card(Request(url)).body)
    assert body["remotes"][0]["url"] == url and "title" not in body
    assert card(Request(url, "POST")).status == 405
    catalog = ai_catalog([f"{url}/server-card"])
    assert json.loads(catalog(Request(url)).body)["entries"][0]["url"] == f"{url}/server-card"
