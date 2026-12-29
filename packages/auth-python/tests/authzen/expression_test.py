import pytest

from zitadel_auth.authzen.expression import ZitadelCelSubset
from zitadel_auth.failure.failure import ZitadelAuthError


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
