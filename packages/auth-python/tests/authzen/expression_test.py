import pytest

from zitadel_auth.authzen.expression import cel_subset
from zitadel_auth.failure.failure import ZitadelAuthError


def test_CELSubset() -> None:
    values = {"token": {"sub": "ada", "n": {"a": 1}}, "params": {}}
    assert cel_subset.evaluate("$token.sub", values).value == "ada"
    assert cel_subset.evaluate("$token.n.a", values).value == 1
    assert not cel_subset.evaluate("$token.?none", values).present
    assert cel_subset.evaluate("plain", values).value == "plain"
    assert cel_subset.evaluate("$$x", values).value == "$x"
    for refused in ("$token", "$other.x", "$token.sub + 'a'"):
        with pytest.raises(ZitadelAuthError):
            cel_subset.evaluate(refused, values)
