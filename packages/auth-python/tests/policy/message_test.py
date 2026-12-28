import pytest

from zitadel_auth.policy.message import parse_strict


def test_Parse() -> None:
    assert parse_strict('{"method":"tools/call","params":{"name":"a"}}')["method"] == "tools/call"
    for text in (
        '{"method":"a","method":"b"}',
        '{"Method":"a"}',
        '{"params":{"name":1}}',
        '{"params":{"arguments":{"n":9007199254740993}}}',
        "[" * 100 + "]" * 100,
        "null",
        "NaN",
    ):
        with pytest.raises(ValueError):
            parse_strict(text)


def test_ParseAgreesWithTheServer() -> None:
    for body in (
        '{"method":"tools/call","params":{"name":"a","ref":{"name":"b"}}}',
        '{"method":"resources/read","params":{"uri":"file:///a","ref":{"uri":"file:///b"}}}',
    ):
        assert parse_strict(body)
    for bad in (
        '{"method":"tools/call","param\u017f":{"name":"x"}}',
        '{"method":"tools/call","params":{"name":"x","argument\u017f":{}}}',
        '{"method":"tools/call","params":{"name":"x","arguments":{"listId":"a","li\u017ftId":"b"}}}',
        '{"method":"tools/call","params":{"name":"x","arguments":{"id":9007199254740993}}}',
        '{"method":"tools/call","params":{"name":"x\\ud800"}}',
    ):
        with pytest.raises(ValueError):
            parse_strict(bad)
