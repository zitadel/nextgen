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


@pytest.mark.parametrize("kind", [ids.ZitadelIssuer, ids.ZitadelResourceUrl])
@pytest.mark.parametrize(
    "address",
    ["https://user:s3cret@a.example", "https://user@a.example/x", "https://@a.example"],
)
def test_RefusesUserInfo(kind: type[str], address: str) -> None:
    with pytest.raises(ZitadelAuthError) as refused:
        kind.from_string(address)  # type: ignore[attr-defined]
    assert "s3cret" not in str(refused.value)
    assert kind.from_string("https://a.example/@x") == "https://a.example/@x"  # type: ignore[attr-defined]
