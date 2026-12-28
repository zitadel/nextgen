"""Remembers proofs, so that each one works once."""

from __future__ import annotations

import hashlib

from zitadel_auth.failure.failure import ZitadelAuthError
from zitadel_auth.internal.text import b64url
from zitadel_auth.port.port import ZitadelCache


class ZitadelReplayGuard:
    def __init__(self, cache: ZitadelCache) -> None:
        self._cache = cache

    def first(self, kind: str, value: str, life_seconds: float) -> bool:
        """True the first time. The value is kept only as a hash."""
        digest = hashlib.sha256(value.encode("utf-8", "surrogatepass")).digest()
        key = f"zitadel:replay:{kind}:{b64url(digest)}"
        try:
            return self._cache.add_if_absent(key, max(life_seconds, 1))
        except ZitadelAuthError:
            raise
        except Exception as cause:
            raise ZitadelAuthError("store_unavailable", cause=cause) from cause
