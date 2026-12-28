import secrets

import pytest

from zitadel_auth.authorize.authorize import ZitadelPkceStep, ZitadelStateStep
from zitadel_auth.client.registration import ZitadelFixedRegistration
from zitadel_auth.client.testkit import registration_contract
from zitadel_auth.config.config import ZitadelLifetime
from zitadel_auth.credential.credential import ZitadelPublicCredential
from zitadel_auth.credential.sealer import ZitadelSealer
from zitadel_auth.credential.token import ZitadelSecret
from zitadel_auth.dialect.dialect import ZitadelV4Dialect, ZitadelV5Dialect
from zitadel_auth.grant.grant import ZitadelServiceGrant
from zitadel_auth.metadata.metadata import ZitadelServerMetadata
from zitadel_auth.port.port import ZitadelMemoryCache, ZitadelMemoryLocker, system_clock
from zitadel_auth.session.sources import ZitadelCookieSession, ZitadelMemoryStore
from zitadel_auth.testkit import contracts
from zitadel_auth.testkit.issuer import fake_signer

_SERVER = ZitadelServerMetadata(
    issuer="https://id.example.com", token_endpoint="https://id.example.com/token"
)
_SEALER = ZitadelSealer([ZitadelSecret(secrets.token_hex(16))])


def _cases() -> list:
    cookie = ZitadelCookieSession(
        sealer=_SEALER, lifetime=ZitadelLifetime(3600, 86_400), clock=system_clock
    )
    return [
        *contracts.cache_contract(ZitadelMemoryCache),
        *contracts.locker_contract(ZitadelMemoryLocker),
        *contracts.signer_contract(fake_signer),
        *contracts.credential_contract(lambda: ZitadelPublicCredential("app")),
        *contracts.authorize_step_contract(ZitadelStateStep),
        *contracts.authorize_step_contract(ZitadelPkceStep),
        *contracts.grant_contract(ZitadelServiceGrant),
        *contracts.session_source_contract(lambda: cookie),
        *contracts.session_store_contract(ZitadelMemoryStore),
        *contracts.session_index_contract(ZitadelMemoryStore),
        *contracts.dialect_contract(ZitadelV4Dialect),
        *contracts.dialect_contract(ZitadelV5Dialect),
        *contracts.clock_contract(lambda: system_clock),
        *registration_contract(
            lambda: ZitadelFixedRegistration(issuer=_SERVER.issuer, client_id="app"), _SERVER
        ),
    ]


@pytest.mark.parametrize("case", _cases(), ids=lambda c: c.name)
def test_ApplicationContracts(case) -> None:
    case.run()
