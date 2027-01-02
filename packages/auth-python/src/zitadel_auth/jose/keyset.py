"""The signing keys of a server, cached, with a limit on how often they are fetched."""

from __future__ import annotations

import contextlib
import contextvars
import json
import threading

from zitadel_auth.failure.failure import ZitadelAuthError
from zitadel_auth.internal.text import parse_json
from zitadel_auth.jose.jose import ZitadelPublicKey
from zitadel_auth.port.port import ZitadelServices
from zitadel_auth.port.transport import Headers, Request, fetch
from zitadel_auth.telemetry.telemetry import ZitadelAttributes, observe, server

# Keys are not used longer than this after the fetch that brought them.
_MAX_AGE = 86_400


def _fetched_at(stored: str, now: float) -> float:
    """The time of the fetch of a cached set. A set without one is taken as new."""
    try:
        body = parse_json(stored)
    except ValueError:
        return now
    fetched = body.get("fetched") if isinstance(body, dict) else None
    return float(fetched) if isinstance(fetched, int) else now


def _public_keys(text: str) -> tuple[ZitadelPublicKey, ...]:
    """The signing keys of a key set, without keys of an unknown kind."""
    try:
        body = parse_json(text)
    except ValueError:
        return ()
    entries = body.get("keys") if isinstance(body, dict) else None
    found = []
    for jwk in entries if isinstance(entries, list) else []:
        # An entry that is no object must not disable the other keys.
        if not isinstance(jwk, dict):
            continue
        name = jwk.get("alg")
        if name is None:
            name = (
                "RS256"
                if jwk.get("kty") == "RSA"
                else {"P-256": "ES256", "P-384": "ES384", "Ed25519": "EdDSA"}.get(
                    str(jwk.get("crv"))
                )
            )
        ops = jwk.get("key_ops", ["verify"])
        verifies = isinstance(ops, list) and "verify" in ops
        if name is None or jwk.get("use") == "enc" or not verifies:
            continue
        kid = jwk.get("kid")
        found.append(ZitadelPublicKey(jwk, name, kid if isinstance(kid, str) and kid else None))
    return tuple(found)


class ZitadelKeySet:
    """Keys are refreshed after 10 minutes and, at most every 30 seconds, for an unknown ID."""

    def __init__(self, url: str, services: ZitadelServices) -> None:
        self._url = url
        self._services = services
        self._keys: tuple[ZitadelPublicKey, ...] = ()
        self._read_at = float("-inf")
        self._fetched_at = float("-inf")
        self._tried_at = float("-inf")
        self._failed: ZitadelAuthError | None = None
        # Guards the state only, never a read of the cache or the server.
        self._lock = threading.Lock()
        self._pending: threading.Event | None = None

    def _take_over(self, old: ZitadelKeySet) -> None:
        """Keeps the keys of an old address, as stale keys, until this one returns a usable set."""
        self._keys = old._keys
        self._fetched_at = old._fetched_at

    def keys(self, key_id: str | None = None) -> tuple[ZitadelPublicKey, ...]:
        with self._lock:
            now = self._services.clock.now()
            if self._keys and now - self._fetched_at >= _MAX_AGE:
                self._keys = ()
                self._read_at = float("-inf")
                if self._pending is None:
                    self._tried_at = float("-inf")
            stale = now - self._read_at > 600
            unknown = key_id is not None and not any(k.key_id == key_id for k in self._keys)
            pending = self._pending
            mine = pending is None and (stale or unknown) and now - self._tried_at > 30
            if mine:
                self._tried_at = now
                pending = self._pending = threading.Event()
                reason = "start" if not self._keys else "unknown_key" if unknown else "refresh"
        if mine:
            assert pending is not None
            if self._keys and not unknown:
                # A refresh that only renews known keys never delays or fails a check.
                context = contextvars.copy_context()
                threading.Thread(
                    target=context.run,
                    args=(self._refresh, reason, now, key_id, pending),
                    daemon=True,
                ).start()
            else:
                self._fetch(reason, now, key_id, pending)
        elif pending is not None and (not self._keys or unknown):
            # A known key never waits for the fetch of another request.
            pending.wait()
            # That fetch can have read a cache that does not have this key yet.
            if self._keys and self._failed is None and not self._has(key_id):
                return self.keys(key_id)
        if not self._keys:
            raise ZitadelAuthError("server_unavailable")
        # The key can be a new one that the failed fetch would have brought.
        if self._failed is not None and not self._has(key_id):
            raise self._failed
        return self._keys

    def _refresh(
        self, reason: str, now: float, key_id: str | None, pending: threading.Event
    ) -> None:
        with contextlib.suppress(ZitadelAuthError):
            self._fetch(reason, now, key_id, pending)

    def _fetch(self, reason: str, now: float, key_id: str | None, pending: threading.Event) -> None:
        try:
            with observe(
                ZitadelAttributes.SPAN_KEYS_FETCH,
                {ZitadelAttributes.KEYS_REASON: reason, **server(self._url)},
            ):
                self._read(now, key_id)
        finally:
            with self._lock:
                self._pending = None
            pending.set()

    def _has(self, key_id: str | None) -> bool:
        return key_id is None or any(k.key_id == key_id for k in self._keys)

    def _read(self, now: float, key_id: str | None) -> None:
        cache = self._services.cache
        key = f"zitadel:keys:{self._url}"
        try:
            # Only the first load can come from the cache: later ones look for new keys.
            if not self._keys and self._read_at < 0:
                try:
                    stored = cache.get(key)
                except Exception:
                    stored = None
                at = now if stored is None else _fetched_at(stored, now)
                expired = now - at >= _MAX_AGE
                # The time goes first: another thread drops keys that look too old.
                self._fetched_at = at
                self._keys = () if stored is None or expired else _public_keys(stored)
                # A cache that does not have a new key yet must not hide it.
                if self._keys and self._has(key_id):
                    self._read_at = now
                    self._tried_at = float("-inf")
                    self._failed = None
                    return
            answer = fetch(
                self._services.transport,
                Request(self._url, headers=Headers({"accept": "application/json"})),
                self._services.timeout,
            )
            if not answer.ok:
                raise OSError(f"status {answer.status}")
            text = answer.body.decode("utf-8")
            keys = _public_keys(text)
            if not keys:
                raise ValueError("no usable signing key")
            self._fetched_at = now
            self._keys = keys
            self._read_at = now
            self._failed = None
            # A failing cache only costs another fetch.
            with contextlib.suppress(Exception):
                stamped = json.dumps({**parse_json(text), "fetched": int(now)})
                cache.put(key, stamped, _MAX_AGE)
        except Exception as cause:
            self._failed = ZitadelAuthError("server_unavailable", cause=cause)
            # Without any key the next request tries again.
            if not self._keys:
                self._tried_at = float("-inf")
            raise self._failed from cause
