import json
import time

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


@pytest.mark.parametrize(
    "bad",
    [
        '[{"method":"ping"}]',
        "",
        '{"method":"ping"} {}',
        '{"method":"tools/call","params":{"name":"a","arguments":{"t":1,"t":2}}}',
        '{"method":1}',
        '{"method":"tools/call","params":{"Name":"x"}}',
    ],
)
def test_RefusesABadMessage(bad: str) -> None:
    with pytest.raises(ValueError):
        parse_strict(bad)


@pytest.mark.parametrize(
    "number",
    [
        "9007199254740993.0",
        "1.00000000000000001",
        "1e-400",
        "1.5e-9223372036854775808",
    ],
)
def test_RefusesTheArgumentNumber(number: str) -> None:
    with pytest.raises(ValueError):
        parse_strict(f'{{"params":{{"arguments":{{"n":{number}}}}}}}')


def test_RefusesANumberThatLosesDigitsOutsideTheArgumentsWithAnyError() -> None:
    with pytest.raises(ValueError):
        parse_strict('{"params":{"_meta":{"id":9007199254740993}}}')


def test_RefusesATaskIDThatIsANumberWithAnyError() -> None:
    with pytest.raises(ValueError):
        parse_strict('{"method":"tasks/get","params":{"taskId":1}}')


def test_RefusesAStringThatNeverEndsWithAnyError() -> None:
    start = time.perf_counter()
    with pytest.raises(ValueError):
        parse_strict('"' + '\\"' * 100_000)
    assert time.perf_counter() - start < 1


def test_KeepsTheCaseOfToolArguments() -> None:
    body = (
        '{"jsonrpc":"2.0","id":1,"method":"tools/call",'
        '"params":{"name":"x","arguments":{"team_id":"a","Name":"data"}}}'
    )
    assert parse_strict(body) == json.loads(body)


def test_KeepsExactArgumentNumbers() -> None:
    body = '{"params":{"arguments":{"n":[1.0,1e30,-1.5e30,0.0,0.30000000000000004]}}}'
    assert parse_strict(body) == json.loads(body)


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
def test_RefusesTheFractionThatLosesDigits(number: str) -> None:
    with pytest.raises(ValueError, match="loses digits"):
        parse_strict(f'{{"params":{{"arguments":{{"n":{number}}}}}}}')


def test_RefusesANumberThatLosesDigitsOutsideTheArguments() -> None:
    with pytest.raises(ValueError, match="loses digits"):
        parse_strict('{"params":{"_meta":{"id":9007199254740993}}}')


def test_RefusesATaskIDThatIsANumber() -> None:
    with pytest.raises(ValueError, match="taskId"):
        parse_strict('{"method":"tasks/get","params":{"taskId":1}}')


def test_RefusesAStringThatNeverEnds() -> None:
    start = time.perf_counter()
    with pytest.raises(ValueError):
        parse_strict('"' + '\\"' * 100_000)
    assert time.perf_counter() - start < 1
