from zitadel_auth.telemetry.telemetry import observe, server


def test_RunsTheWorkWhenNothingListens() -> None:
    with observe("zitadel.none", {"a": 1}) as seen:
        assert seen["a"] == 1


def test_NamesTheHostOnly() -> None:
    assert server("https://issuer.example.com/path?secret=1") == {
        "server.address": "issuer.example.com"
    }
    assert server("nonsense") == {}
