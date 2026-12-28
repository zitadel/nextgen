import pytest

from zitadel_auth.client.registration import ZitadelFixedRegistration
from zitadel_auth.client.testkit import registration_contract
from zitadel_auth.metadata.metadata import ZitadelServerMetadata

_SERVER = ZitadelServerMetadata(
    issuer="https://id.example.com", token_endpoint="https://id.example.com/token"
)


@pytest.mark.parametrize(
    "case",
    registration_contract(
        lambda: ZitadelFixedRegistration(issuer=_SERVER.issuer, client_id="app"), _SERVER
    ),
    ids=lambda c: c.name,
)
def test_FixedRegistration(case) -> None:
    case.run()
