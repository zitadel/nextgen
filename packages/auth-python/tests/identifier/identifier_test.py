import pytest

from zitadel_auth.failure.failure import ZitadelAuthError
from zitadel_auth.identifier import identifier as ids


def test_StringsAndFromRoundTrip() -> None:
    for kind in (ids.ZitadelUserId, ids.ZitadelTeamId, ids.ZitadelClientId, ids.ZitadelKeyId):
        assert str(kind.from_string("abc")) == "abc"
        with pytest.raises(ZitadelAuthError):
            kind.from_string("")
    assert str(ids.ZitadelRole.from_string("admin")) == "admin"
    assert str(ids.ZitadelScope.from_string("read")) == "read"
    assert ids.ZitadelRole("a") != ids.ZitadelScope("a")


def test_ResourceURLAudienceKeepsText() -> None:
    address = "https://api.example.com"
    assert str(ids.ZitadelResourceUrl.from_string(address)) == address
    assert str(ids.ZitadelAudience.from_string(address + "/")) == address + "/"
