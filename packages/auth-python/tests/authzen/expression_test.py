import pytest

from zitadel_auth.authzen.expression import ZitadelCelSubset
from zitadel_auth.failure.failure import ZitadelAuthError
from zitadel_auth.policy.coaz import coaz_questions, fill_coaz
from zitadel_auth.policy.policy import create

_INPUT = {"token": {"sub": "u"}, "params": {"arguments": {"id": "7", "list": [1]}}}

_EVALUATION = {
    "action": {"name": "refund"},
    "resource": {"type": "invoice", "id": "$params.arguments.id"},
    "context": {"agent": "$token.?client_id"},
}

_FILE_TOKEN = {"sub": "ada", "aud": ["x"]}
_FILE_PARAMS = {"name": "refund", "arguments": {"invoiceId": "7", "amount": 2}}

_EXPRESSIONS = [
    ("token.sub", "ada", True),
    ("params.arguments.invoiceId", "7", True),
    ("params.arguments.amount", 2, True),
    ("params.name", "refund", True),
    ("'text'", "text", True),
    ("12", 12, True),
    ("true", True, True),
    ("token.?client_id", None, False),
]

_REFUSED = [
    "token.client_id",
    "size(token.sub)",
    "token.sub + 'a'",
    "other.x",
    "token",
    "params.arguments.invoiceId.more",
]


def test_CELSubset() -> None:
    values = {"token": {"sub": "ada", "n": {"a": 1}}, "params": {}}
    assert ZitadelCelSubset().evaluate("$token.sub", values).value == "ada"
    assert ZitadelCelSubset().evaluate("$token.n.a", values).value == 1
    assert not ZitadelCelSubset().evaluate("$token.?none", values).present
    assert ZitadelCelSubset().evaluate("plain", values).value == "plain"
    assert ZitadelCelSubset().evaluate("$$x", values).value == "$x"
    for refused in ("$token", "$other.x", "$token.sub + 'a'"):
        with pytest.raises(ZitadelAuthError):
            ZitadelCelSubset().evaluate(refused, values)


@pytest.mark.parametrize(
    ("expression", "value"),
    [("$token.sub", "u"), ("$params.arguments.id", "7"), ("literal", "literal"), ("$$x", "$x")],
)
def test_Fills(expression: str, value: str) -> None:
    found = ZitadelCelSubset().evaluate(expression, _INPUT)
    assert (found.present, found.value) == (True, value)


def test_LeavesAMissingOptionalKeyOut() -> None:
    assert ZitadelCelSubset().evaluate("$token.?client_id", _INPUT).present is False


@pytest.mark.parametrize(
    "expression",
    [
        "$token.missing",
        "$token.constructor",
        "$other.x",
        "$token.sub + 'x'",
        "$params.arguments.list[0]",
        *(f"${one}" for one in _REFUSED),
    ],
)
def test_Refuses(expression: str) -> None:
    with pytest.raises(ZitadelAuthError) as raised:
        ZitadelCelSubset().evaluate(expression, {"token": _FILE_TOKEN, "params": _FILE_PARAMS})
    assert raised.value.setting == "expression"


def test_BuildsTheMetaKeyAndFillsTheQuestion() -> None:
    assert "net.openid.authzen/coaz-mcp" in create(coaz=[_EVALUATION])
    question = fill_coaz(_EVALUATION, _INPUT)
    assert question.subject.type == "identity" and question.subject.id == "u"
    assert question.action == "refund"
    assert (question.resource.type, question.resource.id) == ("invoice", "7")
    assert question.context == {}


@pytest.mark.parametrize(
    "change",
    [
        {"subject": {"type": "identity", "id": "someone"}},
        {"resource": {"type": "x", "id": "$a.b"}},
        {"for_each": "x"},
    ],
)
def test_RefusesTheMapping(change: dict) -> None:
    with pytest.raises(ZitadelAuthError) as raised:
        create(coaz=[{**_EVALUATION, **change}])
    assert raised.value.setting == "coaz"


@pytest.mark.parametrize(
    ("expression", "value", "present"), _EXPRESSIONS, ids=[row[0] for row in _EXPRESSIONS]
)
def test_Expression(expression: str, value: object, present: bool) -> None:
    input = {"token": _FILE_TOKEN, "params": _FILE_PARAMS}
    found = ZitadelCelSubset().evaluate(f"${expression}", input)
    assert found.present is present
    if present:
        assert found.value == value


def test_RefusesASubjectInsideOneOfTheEvaluations() -> None:
    mapping = {
        "evaluations": [{"subject": {"type": "group", "id": "$token.sub"}}],
        "action": {"name": "a"},
        "resource": {"type": "t", "id": "1"},
    }
    with pytest.raises(ZitadelAuthError) as raised:
        coaz_questions(mapping)
    assert raised.value.setting == "coaz"
