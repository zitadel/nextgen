from __future__ import annotations

from typing import Any

import pytest
from cryptography.hazmat.primitives import serialization
from cryptography.hazmat.primitives.asymmetric import ec, rsa

from zitadel_auth.auth import ZitadelAuth
from zitadel_auth.config.config import ZitadelAuthConfig
from zitadel_auth.failure.failure import ZitadelAuthError
from zitadel_auth.jose.jose import ZitadelPemSigner
from zitadel_auth.options import ZitadelAuthOptions
from zitadel_auth.proof.dpop import ZitadelDPoPSender

_CONFIG = ZitadelAuthConfig(issuer="https://id.example.com", client_id="app")


class _Receiver:
    def receive(self, request: Any) -> Any:
        return None


@pytest.mark.parametrize(
    "receivers", [{"logout-messages": None}, {"/logout": _Receiver()}, {"": _Receiver()}]
)
def test_RefusesAMissingPart(receivers: Any) -> None:
    with pytest.raises(ZitadelAuthError, match="config_invalid"):
        ZitadelAuth(_CONFIG, ZitadelAuthOptions(logout_receivers=receivers))


def _signer(curve: ec.EllipticCurve, algorithm: Any) -> ZitadelPemSigner:
    pem = ec.generate_private_key(curve).private_bytes(
        serialization.Encoding.PEM,
        serialization.PrivateFormat.PKCS8,
        serialization.NoEncryption(),
    )
    return ZitadelPemSigner(pem.decode(), algorithm=algorithm)


def _rsa_signer() -> ZitadelPemSigner:
    pem = rsa.generate_private_key(65537, 2048).private_bytes(
        serialization.Encoding.PEM,
        serialization.PrivateFormat.PKCS8,
        serialization.NoEncryption(),
    )
    return ZitadelPemSigner(pem.decode(), algorithm="RS256")


def test_BuildsWithAnES256Key() -> None:
    ZitadelAuth(_CONFIG, ZitadelAuthOptions(dpop=_signer(ec.SECP256R1(), "ES256")))


_GOOD = _signer(ec.SECP256R1(), "ES256")
_REFUSED: list[tuple[str, dict[str, Any]]] = [
    ("a key without a public part", {"dpop": object()}),
    ("an RS256 key", {"dpop": _rsa_signer()}),
    ("an ES384 key", {"dpop": _signer(ec.SECP384R1(), "ES384")}),
    ("two proofs", {"dpop": _GOOD, "proof_sender": ZitadelDPoPSender(_GOOD)}),
]


@pytest.mark.parametrize(("_name", "options"), _REFUSED)
def test_RefusesAKeyThatItCannotUse(_name: str, options: dict[str, Any]) -> None:
    with pytest.raises(ZitadelAuthError, match="config_invalid"):
        ZitadelAuth(_CONFIG, ZitadelAuthOptions(**options))
