import pytest

from zitadel_auth.policy.message import parse_strict


def test_Parse() -> None:
    assert parse_strict('{"method":"tools/call","params":{"name":"a"}}')["method"] == "tools/call"
    for text in (
        '{"method":"a","method":"b"}',
        '{"Method":"a"}',
        '{"params":{"name":1}}',
        '{"params":{"arguments":{"n":9007199254740993}}}',
        '{"params":{"arguments":{"n":9007199254740993.0}}}',
        '{"params":{"arguments":{"n":1.00000000000000001}}}',
        '{"params":{"arguments":{"n":1e-400}}}',
        '{"params":{"arguments":{"n":1.5e-9223372036854775808}}}',
        "[" * 100 + "]" * 100,
        "null",
        "NaN",
    ):
        with pytest.raises(ValueError):
            parse_strict(text)


def test_ParseKeepsExactNumbers() -> None:
    assert parse_strict('{"params":{"arguments":{"n":[1.0,1e30,-1.5e30,0.0,0.30000000000000004]}}}')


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


@pytest.mark.parametrize(
    "number", ["1.0000000000000001", "0.1000000000000000000001", "1.5000000000000001e0"]
)
def test_RefusesAFractionThatLosesDigits(number: str) -> None:
    with pytest.raises(ValueError, match="loses digits"):
        parse_strict(f'{{"params":{{"arguments":{{"n":{number}}}}}}}')


def test_RefusesANumberThatLosesDigitsOutsideTheArguments() -> None:
    with pytest.raises(ValueError, match="loses digits"):
        parse_strict('{"params":{"_meta":{"id":9007199254740993}}}')


def test_RefusesATaskIDThatIsANumber() -> None:
    with pytest.raises(ValueError, match="taskId"):
        parse_strict('{"method":"tasks/get","params":{"taskId":1}}')
