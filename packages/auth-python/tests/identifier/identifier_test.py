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


@pytest.mark.parametrize(
    ("kind", "value"),
    [
        (ids.ZitadelResourceUrl, "https://acme.zitadel.cloud"),
        (ids.ZitadelResourceUrl, "https://acme.zitadel.cloud/"),
        (ids.ZitadelResourceUrl, "http://localhost:8080"),
        (ids.ZitadelResourceUrl, "http://127.0.0.1"),
        (ids.ZitadelResourceUrl, "http://[::1]:1"),
        (ids.ZitadelIssuer, "https://acme.zitadel.cloud"),
        (ids.ZitadelIssuer, "https://acme.zitadel.cloud/"),
        (ids.ZitadelIssuer, "http://localhost:8080"),
        (ids.ZitadelIssuer, "http://127.0.0.1"),
        (ids.ZitadelIssuer, "http://[::1]:1"),
    ],
)
def test_KeepsTheTextOf(kind: type[str], value: str) -> None:
    assert str(kind.from_string(value)) == value


@pytest.mark.parametrize(
    ("value", "written"),
    [
        ("https://a.example:443", "https://a.example"),
        ("https://a.example:443/mcp", "https://a.example/mcp"),
        ("HTTPS://A.example:443/Mcp", "HTTPS://A.example/Mcp"),
        ("http://localhost:80/", "http://localhost/"),
        ("http://[::1]:80", "http://[::1]"),
        ("https://a.example:80", "https://a.example:80"),
        ("https://a.example:4430", "https://a.example:4430"),
        ("https://a.example/x:443", "https://a.example/x:443"),
    ],
)
def test_WritesAs(value: str, written: str) -> None:
    assert str(ids.ZitadelResourceUrl.from_string(value)) == written


@pytest.mark.parametrize(
    ("kind", "value", "setting"),
    [
        (ids.ZitadelResourceUrl, "", "resourceUrl"),
        (ids.ZitadelResourceUrl, "acme.zitadel.cloud", "resourceUrl"),
        (ids.ZitadelResourceUrl, "http://example.com", "resourceUrl"),
        (ids.ZitadelResourceUrl, " https://a.example", "resourceUrl"),
        (ids.ZitadelResourceUrl, "https://a.example#f", "resourceUrl"),
        (ids.ZitadelIssuer, "", "issuer"),
        (ids.ZitadelIssuer, "acme.zitadel.cloud", "issuer"),
        (ids.ZitadelIssuer, "http://example.com", "issuer"),
        (ids.ZitadelIssuer, " https://a.example", "issuer"),
        (ids.ZitadelIssuer, "https://a.example#f", "issuer"),
        (ids.ZitadelIssuer, "https://user:s3cret@a.example", "issuer"),
        (ids.ZitadelIssuer, "https://user@a.example/x", "issuer"),
        (ids.ZitadelIssuer, "https://@a.example", "issuer"),
        (ids.ZitadelResourceUrl, "https://user:s3cret@a.example", "resourceUrl"),
        (ids.ZitadelResourceUrl, "https://user@a.example/x", "resourceUrl"),
        (ids.ZitadelResourceUrl, "https://@a.example", "resourceUrl"),
    ],
)
def test_Refuses(kind: type[str], value: str, setting: str) -> None:
    with pytest.raises(ZitadelAuthError) as refused:
        kind.from_string(value)
    assert refused.value.setting == setting
    assert "s3cret" not in str(refused.value)


@pytest.mark.parametrize("kind", [ids.ZitadelIssuer, ids.ZitadelResourceUrl])
def test_KeepsAnAtSignInThePath(kind: type[str]) -> None:
    assert str(kind.from_string("https://a.example/@x")) == "https://a.example/@x"


def test_KeepsTheSlashAsAnAudience() -> None:
    assert (
        str(ids.ZitadelResourceUrl.from_string("https://api.example.com"))
        == "https://api.example.com"
    )
    address = ids.ZitadelResourceUrl.from_string("https://api.example.com/")
    assert str(ids.ZitadelAudience.from_string(address)) == "https://api.example.com/"


@pytest.mark.parametrize(
    ("kind", "value"),
    [
        (ids.ZitadelAudience, "abc/"),
        (ids.ZitadelClientId, "abc/"),
        (ids.ZitadelIdpId, "123"),
        (ids.ZitadelKeyId, "abc/"),
        (ids.ZitadelProjectId, "abc/"),
        (ids.ZitadelRole, "abc/"),
        (ids.ZitadelScope, "abc/"),
        (ids.ZitadelServerSessionId, "abc/"),
        (ids.ZitadelSessionId, "abc/"),
        (ids.ZitadelTeamId, "abc/"),
        (ids.ZitadelUserId, "abc/"),
    ],
)
def test_KeepsTheText(kind: type, value: str) -> None:
    assert str(kind.from_string(value)) == value


@pytest.mark.parametrize(
    ("kind", "value", "setting"),
    [
        (ids.ZitadelAudience, "", "audience"),
        (ids.ZitadelClientId, "", "clientId"),
        (ids.ZitadelIdpId, "", "idpId"),
        (ids.ZitadelKeyId, "", "keyId"),
        (ids.ZitadelProjectId, "", "projectId"),
        (ids.ZitadelRole, "", "role"),
        (ids.ZitadelScope, "", "scope"),
        (ids.ZitadelScope, "a b", "scope"),
        (ids.ZitadelServerSessionId, "", "serverSessionId"),
        (ids.ZitadelSessionId, "", "sessionId"),
        (ids.ZitadelTeamId, "", "teamId"),
        (ids.ZitadelUserId, "", "userId"),
    ],
)
def test_RefusesAnInvalidValue(kind: type, value: str, setting: str) -> None:
    with pytest.raises(ZitadelAuthError) as refused:
        kind.from_string(value)
    assert refused.value.setting == setting


def test_WritesBackTheScopesThatItRead() -> None:
    assert [str(ids.ZitadelScope.from_string(one)) for one in ["a", "b"]] == ["a", "b"]
