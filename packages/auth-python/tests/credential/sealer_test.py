import pytest

import vectors
from zitadel_auth.credential.sealer import ZitadelSealer
from zitadel_auth.credential.token import ZitadelSecret
from zitadel_auth.failure.failure import ZitadelAuthError

_COOKIE = vectors.load("cookie")


def test_OpenSharedVectors() -> None:
    sealer = ZitadelSealer([ZitadelSecret(_COOKIE["secret"])])
    for case in _COOKIE["cases"]:
        assert sealer.open(case["purpose"], case["sealed"]) == case["plaintext"]
    assert {c["purpose"] for c in _COOKIE["cases"]} <= set(_COOKIE["purposes"])


def test_SealerRotationAndPurpose() -> None:
    old, new = ZitadelSecret("a" * 32), ZitadelSecret("b" * 32)
    sealed = ZitadelSealer([old]).seal("one", "text")
    assert ZitadelSealer([new, old]).open("one", sealed) == "text"
    assert ZitadelSealer([new]).open("one", sealed) is None
    assert ZitadelSealer([old]).open("two", sealed) is None
    assert ZitadelSealer([old]).open("one", sealed[:-2] + "AA") is None


def test_SealerNeedsLongSecrets() -> None:
    with pytest.raises(ZitadelAuthError):
        ZitadelSealer([ZitadelSecret("short")])
    with pytest.raises(ZitadelAuthError):
        ZitadelSealer([])
