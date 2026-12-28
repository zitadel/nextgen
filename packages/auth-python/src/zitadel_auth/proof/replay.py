"""Remembers proofs, so that each one works once."""

from __future__ import annotations

import hashlib

from zitadel_auth.failure.failure import ZitadelAuthError
from zitadel_auth.internal.text import b64url
from zitadel_auth.port.port import ZitadelCache, ZitadelQuota


def _digest(value: str, errors: str = "surrogatepass") -> str:
    return b64url(hashlib.sha256(value.encode("utf-8", errors)).digest())


class ZitadelReplayGuard:
    def __init__(self, cache: ZitadelCache) -> None:
        self._cache = cache

    def first(
        self, kind: str, value: str, life_seconds: float, quota: ZitadelQuota | None = None
    ) -> bool:
        """True the first time. The value and the owner are kept only as hashes.

        ``quota`` counts the value against an owner. A new value of an owner that is at the
        limit is refused with ``proof_limit_reached``. A lone surrogate of the owner is hashed as
        its escape, as the other libraries write it.
        """
        key = f"zitadel:replay:{kind}:{_digest(value)}"
        life = max(life_seconds, 1)
        try:
            if quota is None:
                return self._cache.add_if_absent(key, life)
            owner = f"zitadel:replay:owner:{_digest(quota.owner, 'backslashreplace')}"
            outcome = self._cache.add_within_limit(key, life, ZitadelQuota(owner, quota.limit))
        except ZitadelAuthError:
            raise
        except Exception as cause:
            raise ZitadelAuthError("store_unavailable", cause=cause) from cause
        if outcome == "added":
            return True
        if outcome == "present":
            return False
        code = "proof_limit_reached" if outcome == "over_limit" else "store_unavailable"
        raise ZitadelAuthError(code)
