"""Seals cookie values: base64url(0x01 || nonce || AES-256-GCM), key = HKDF-SHA256 per purpose."""

from __future__ import annotations

import secrets as random
from collections.abc import Sequence

from cryptography.exceptions import InvalidTag
from cryptography.hazmat.primitives.ciphers.aead import AESGCM
from cryptography.hazmat.primitives.hashes import SHA256
from cryptography.hazmat.primitives.kdf.hkdf import HKDF

from zitadel_auth.credential.token import ZitadelSecret
from zitadel_auth.failure.failure import config_invalid
from zitadel_auth.internal.text import b64url, from_b64url


def _derive(secret: ZitadelSecret, purpose: str) -> AESGCM:
    info = f"zitadel/v1/{purpose}".encode()
    key = HKDF(algorithm=SHA256(), length=32, salt=None, info=info)
    return AESGCM(key.derive(secret.reveal().encode()))


class ZitadelSealer:
    """The first secret seals, every secret opens, so that a secret can be rotated."""

    def __init__(self, secrets: Sequence[ZitadelSecret]) -> None:
        if not secrets or any(len(one.reveal().encode()) < 32 for one in secrets):
            raise config_invalid("secrets")
        self._secrets = tuple(secrets)

    def seal(self, purpose: str, plain: str) -> str:
        nonce = random.token_bytes(12)
        sealed = _derive(self._secrets[0], purpose).encrypt(nonce, plain.encode(), purpose.encode())
        return b64url(b"\x01" + nonce + sealed)

    def open(self, purpose: str, value: str) -> str | None:
        """The plain text, or None for a value that no secret opens."""
        try:
            raw = from_b64url(value)
        except ValueError:
            return None
        if len(raw) < 29 or raw[0] != 1:
            return None
        for secret in self._secrets:
            try:
                plain = _derive(secret, purpose).decrypt(raw[1:13], raw[13:], purpose.encode())
            except InvalidTag:
                continue
            return plain.decode("utf-8", errors="replace")
        return None
