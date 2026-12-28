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
