import secrets

import pytest
from cryptography.hazmat.primitives.asymmetric import rsa
from helpers import encrypted, pem_of

from zitadel_auth.auth import ZitadelAuth
from zitadel_auth.authorize.authorize import (
    ZitadelAssurance,
    ZitadelAssuranceStep,
    ZitadelIssuerStep,
    ZitadelPkceStep,
    ZitadelResourceStep,
    ZitadelStateStep,
)
from zitadel_auth.config.config import ZitadelLifetime
from zitadel_auth.credential.credential import ZitadelPublicCredential, ZitadelSecretCredential
from zitadel_auth.credential.sealer import ZitadelSealer
from zitadel_auth.credential.token import ZitadelAccessToken, ZitadelRefreshToken, ZitadelSecret
from zitadel_auth.dialect.dialect import (
    ZitadelExpectation,
    ZitadelV4Dialect,
    ZitadelV5Dialect,
)
from zitadel_auth.grant.grant import (
    ZitadelAssertionGrant,
    ZitadelCodeGrant,
    ZitadelRefreshGrant,
    ZitadelServiceGrant,
)
from zitadel_auth.identifier.identifier import ZitadelRole
from zitadel_auth.jose.jose import ZitadelPemDecrypter
from zitadel_auth.options import ZitadelAuthOptions
from zitadel_auth.permission.permission import ZitadelQuestion, ZitadelRoleDecider
from zitadel_auth.port.port import ZitadelMemoryCache, ZitadelMemoryLocker, system_clock
from zitadel_auth.proof.signature import ZitadelHttpSignatureChecker, ZitadelHttpSignatureSender
from zitadel_auth.session.sources import (
    ZitadelCookieSession,
    ZitadelMemoryStore,
    ZitadelStoredSession,
)
from zitadel_auth.testkit import contracts
from zitadel_auth.testkit.fakes import ZitadelFakeUser, ZitadelFixedClock
from zitadel_auth.testkit.issuer import ZitadelFakeIssuer, fake_signer

_RSA = rsa.generate_private_key(65537, 2048)

_SEALER = ZitadelSealer([ZitadelSecret(secrets.token_hex(16))])
_LIFETIME = ZitadelLifetime(3600, 86_400)
_ID = "https://id.example.com"


class _Hook:
    def after_login(self, session):
        return session


class _Keeping:
    def token(self):
        return ZitadelAccessToken("t")


def _contracts() -> list[tuple[str, contracts.ZitadelContractCase]]:
    token = ".".join(encrypted({"alg": "RSA-OAEP-256", "enc": "A256GCM"}, _RSA))
    secret = ZitadelSecret("0123456789abcdef0123456789abcdef")
    signer = fake_signer()
    sender = ZitadelHttpSignatureSender(signer)
    checker = ZitadelHttpSignatureChecker([signer.public_key()])
    cookie = ZitadelCookieSession(sealer=_SEALER, lifetime=_LIFETIME, clock=system_clock)
    stored = ZitadelStoredSession(
        store=ZitadelMemoryStore(), sealer=_SEALER, lifetime=_LIFETIME, clock=system_clock
    )
    issuer = ZitadelFakeIssuer()
    session_stored = ZitadelStoredSession(
        store=ZitadelMemoryStore(), sealer=_SEALER, lifetime=_LIFETIME, clock=issuer.clock
    )
    auth = ZitadelAuth(
        issuer.config(),
        ZitadelAuthOptions(transport=issuer, clock=issuer.clock, session_source=session_stored),
    )
    api = auth.resource("https://api.example.com")
    issuer.log_in(ZitadelFakeUser("ada"))
    token_value = ZitadelAccessToken(issuer.token({"aud": ["https://api.example.com"]}))
    claims = ZitadelFakeUser("ada").with_role("admin").in_team("acme").claims()
    principal = ZitadelV4Dialect().principal(claims, None)
    grants = (
        ZitadelCodeGrant(code="c", redirect_url="https://app.example.com/cb", verifier="v"),
        ZitadelRefreshGrant(ZitadelRefreshToken("r")),
        ZitadelServiceGrant(),
        ZitadelAssertionGrant(signer=fake_signer(), subject="u", audience=_ID),
    )
    steps = (
        ZitadelStateStep(),
        ZitadelPkceStep(),
        ZitadelIssuerStep(),
        ZitadelResourceStep("https://api.example.com"),
        ZitadelAssuranceStep(ZitadelAssurance(False, None, None), ("mfa",)),
    )
    groups: list[tuple[str, list[contracts.ZitadelContractCase]]] = [
        ("cache", contracts.cache_contract(ZitadelMemoryCache)),
        ("locker", contracts.locker_contract(ZitadelMemoryLocker)),
        ("clock", contracts.clock_contract(lambda: system_clock)),
        ("clock", contracts.clock_contract(ZitadelFixedClock)),
        ("signer", contracts.signer_contract(fake_signer)),
        (
            "decrypter",
            contracts.decrypter_contract(lambda: ZitadelPemDecrypter(pem_of(_RSA)), token, "hello"),
        ),
        ("credential", contracts.credential_contract(lambda: ZitadelPublicCredential("app"))),
        (
            "credential",
            contracts.credential_contract(lambda: ZitadelSecretCredential("app", secret)),
        ),
        ("proofSender", contracts.proof_sender_contract(lambda: sender)),
        (
            "proofChecker",
            contracts.proof_checker_contract(
                lambda: checker,
                {},
                lambda: sender.prove(
                    contracts.Request("https://api.example.com/orders"), None, None
                ),
            ),
        ),
        ("sessionSource", contracts.session_source_contract(lambda: cookie)),
        ("sessionSource", contracts.session_source_contract(lambda: stored)),
        ("sessionStore", contracts.session_store_contract(ZitadelMemoryStore)),
        ("sessionIndex", contracts.session_index_contract(ZitadelMemoryStore)),
        ("logoutReceiver", contracts.logout_receiver_contract(lambda: auth.logout.back_channel())),
        (
            "tokenVerifier",
            contracts.token_verifier_contract(
                lambda: api,
                token_value,
                ZitadelExpectation(issuer=auth.issuer, audiences=("https://api.example.com",)),
            ),
        ),
        ("guard", contracts.guard_contract(api.guard)),
        ("guard", contracts.guard_contract(auth.guards.login)),
        ("tokenSource", contracts.token_source_contract(_Keeping)),
        ("loginHook", contracts.login_hook_contract(_Hook)),
        ("dialect", contracts.dialect_contract(ZitadelV4Dialect)),
        ("dialect", contracts.dialect_contract(ZitadelV5Dialect)),
        (
            "decider",
            contracts.decider_contract(
                ZitadelRoleDecider,
                [
                    ZitadelQuestion(principal=principal, subject=ZitadelRole("admin")),
                    ZitadelQuestion(principal=principal, subject=ZitadelRole("owner")),
                ],
            ),
        ),
    ]
    groups += [("grant", contracts.grant_contract(lambda grant=grant: grant)) for grant in grants]
    groups += [
        ("authorizeStep", contracts.authorize_step_contract(lambda step=step: step))
        for step in steps
    ]
    return [(label, case) for label, group in groups for case in group]


@pytest.mark.parametrize(
    "labelled",
    _contracts(),
    ids=lambda labelled: f"{labelled[0]}: {labelled[1].name}",
)
def test_ContractName(labelled: tuple[str, contracts.ZitadelContractCase]) -> None:
    labelled[1].run()
