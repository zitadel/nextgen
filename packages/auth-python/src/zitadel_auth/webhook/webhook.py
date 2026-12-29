"""Verifies the signed calls of ZITADEL Actions, and opens encrypted ones."""

from __future__ import annotations

import hashlib
import hmac
import re
from dataclasses import dataclass

from zitadel_auth.credential.token import ZitadelSecret
from zitadel_auth.failure.failure import ZitadelAuthError, config_invalid
from zitadel_auth.internal.text import b64url, parse_json, to_json
from zitadel_auth.jose.jose import KeyResolver, ZitadelDecrypter, ZitadelJwt
from zitadel_auth.port.port import ZitadelMemoryCache, ZitadelServices
from zitadel_auth.port.transport import Request
from zitadel_auth.proof.replay import ZitadelReplayGuard


@dataclass(frozen=True)
class ZitadelWebhookOptions:
    tolerance_seconds: float = 300
    body_limit: int = 1024 * 1024
    decrypter: ZitadelDecrypter | None = None
    replay: ZitadelReplayGuard | bool | None = None
    """``False`` turns the replay guard off. The default is a guard in memory."""
    keys: KeyResolver | None = None


class ZitadelWebhookVerifier:
    def __init__(
        self,
        signing_key: ZitadelSecret,
        services: ZitadelServices,
        options: ZitadelWebhookOptions | None = None,
    ) -> None:
        options = options or ZitadelWebhookOptions()
        if signing_key is None or not signing_key.reveal():
            raise config_invalid("signingKey")
        if not options.tolerance_seconds > 0:
            raise config_invalid("tolerance")
        if not options.body_limit > 0:
            raise config_invalid("bodyLimit")
        if (options.decrypter is None) != (options.keys is None):
            raise config_invalid("decrypter")
        self._key = signing_key
        self._services = services
        self._options = options
        self._replay: ZitadelReplayGuard | None
        if isinstance(options.replay, ZitadelReplayGuard):
            self._replay = options.replay
        elif options.replay is False:
            self._replay = None
        else:
            self._replay = ZitadelReplayGuard(ZitadelMemoryCache(clock=services.clock))

    def verify(self, request: Request) -> bytes:
        """The body of a call with a valid signature, else ``webhook_invalid``."""
        invalid = ZitadelAuthError("webhook_invalid")
        tolerance = self._options.tolerance_seconds
        header = request.headers.get("zitadel-signature") or ""
        fields = [part.strip().split("=")[:2] for part in header.split(",")]
        fields = [f if len(f) == 2 else [f[0], ""] for f in fields]
        stamp = next((value for name, value in fields if name == "t"), "")
        if not re.fullmatch(r"[0-9]+", stamp) or len(stamp) > 18:
            raise invalid
        if abs(self._services.clock.now() - int(stamp)) > tolerance:
            raise invalid
        body = request.body
        if len(body) > self._options.body_limit:
            raise invalid
        data = f"{stamp}.".encode() + body
        expected = hmac.new(self._key.reveal().encode(), data, hashlib.sha256).digest()
        match = False
        for name, value in fields:
            if name == "v1" and re.fullmatch(r"[0-9a-fA-F]{64}", value):
                match |= hmac.compare_digest(bytes.fromhex(value), expected)
        if not match:
            raise invalid
        replay = self._replay
        # The signed data, not the header: a caller can add text to the header.
        if replay is not None and not replay.first(
            "webhook", b64url(hashlib.sha256(data).digest()), tolerance * 2 + 1
        ):
            raise invalid
        return self._decrypt(body)

    def _decrypt(self, body: bytes) -> bytes:
        text = body.decode("utf-8", "replace")
        decrypter, keys = self._options.decrypter, self._options.keys
        if not re.fullmatch(r"[A-Za-z0-9_-]+(\.[A-Za-z0-9_-]*){4}", text):
            # Whoever sends to an encrypted target encrypts.
            if decrypter is not None:
                raise ZitadelAuthError("webhook_invalid")
            try:
                parse_json(text)
            except ValueError:
                raise ZitadelAuthError("webhook_invalid") from None
            return body
        if decrypter is None or keys is None:
            raise ZitadelAuthError("webhook_invalid")
        try:
            inner = decrypter.decrypt(text)
            claims = ZitadelJwt(clock=self._services.clock).verify(
                inner, keys, require_expiry=False
            )
            return to_json(claims).encode()
        except ZitadelAuthError as cause:
            # Keys that cannot be read now are not the fault of the caller.
            if cause.temporary:
                raise
            raise ZitadelAuthError("webhook_invalid", cause=cause) from cause
