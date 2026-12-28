"""Names of spans, attributes and metrics, and a hook that an application can listen on.

Nothing is recorded until someone subscribes. An OpenTelemetry bridge is a few lines:
start a span in ``subscribe_operations``.
"""

from __future__ import annotations

from collections.abc import Callable, Iterator
from contextlib import AbstractContextManager, contextmanager
from typing import Any
from urllib.parse import urlsplit


class ZitadelAttributes:
    """The names of the library, equal in all Zitadel auth libraries."""

    SPAN_LOGIN_START = "zitadel.login.start"
    SPAN_LOGIN_CALLBACK = "zitadel.login.callback"
    SPAN_SESSION_RENEW = "zitadel.session.renew"
    SPAN_LOGOUT_START = "zitadel.logout.start"
    SPAN_LOGOUT_RECEIVE = "zitadel.logout.receive"
    SPAN_TOKEN_VERIFY = "zitadel.token.verify"
    SPAN_TOKEN_INTROSPECT = "zitadel.token.introspect"
    SPAN_KEYS_FETCH = "zitadel.keys.fetch"
    SPAN_METADATA_FETCH = "zitadel.metadata.fetch"
    SPAN_TOKEN_REQUEST = "zitadel.token.request"
    SPAN_GUARD_DECIDE = "zitadel.guard.decide"
    SPAN_MCP_CALL = "zitadel.mcp.call"
    OPERATION = "zitadel.operation"
    ERROR_CODE = "zitadel.error.code"
    SERVER_ADDRESS = "server.address"
    STATUS_CODE = "http.response.status_code"
    AUTHORIZE_STEPS = "zitadel.authorize.steps"
    RENEWAL_RESULT = "zitadel.renewal.result"
    LOGOUT_REVOKE = "zitadel.logout.revoke"
    LOGOUT_KIND = "zitadel.logout.kind"
    TOKEN_KIND = "zitadel.token.kind"
    KEYS_REASON = "zitadel.keys.reason"
    GRANT_TYPE = "zitadel.grant.type"
    SERVER_ERROR = "zitadel.server.error"
    GUARD_NAME = "zitadel.guard.name"
    GUARD_RESULT = "zitadel.guard.result"
    MCP_METHOD = "mcp.method.name"
    MCP_TOOL = "zitadel.mcp.tool"
    CACHE_KIND = "zitadel.cache.kind"
    CACHE_RESULT = "zitadel.cache.result"
    PROOF_KIND = "zitadel.proof.kind"
    METRIC_DURATION = "zitadel.auth.duration"
    METRIC_TOKEN_REQUESTS = "zitadel.auth.token.requests"
    METRIC_SESSION_RENEWALS = "zitadel.auth.session.renewals"
    METRIC_GUARD_RESULTS = "zitadel.auth.guard.results"
    METRIC_KEYS_FETCHES = "zitadel.auth.keys.fetches"
    METRIC_CACHE_LOOKUPS = "zitadel.auth.cache.lookups"
    METRIC_PROOFS_REPEATED = "zitadel.auth.proofs.repeated"


OperationListener = Callable[[str, dict[str, Any]], AbstractContextManager[None]]
CacheListener = Callable[[str, str], None]

_operations: list[OperationListener] = []
_caches: list[CacheListener] = []


def subscribe_operations(listener: OperationListener) -> Callable[[], None]:
    """The listener gets the name and the attributes of each operation, which it surrounds."""
    _operations.append(listener)
    return lambda: _operations.remove(listener)


def subscribe_cache(listener: CacheListener) -> Callable[[], None]:
    """The listener gets the kind of a cache entry and "hit", "miss" or "repeated"."""
    _caches.append(listener)
    return lambda: _caches.remove(listener)


@contextmanager
def observe(operation: str, attributes: dict[str, Any] | None = None) -> Iterator[dict[str, Any]]:
    found: dict[str, Any] = dict(attributes or {})
    contexts = [listener(operation, found) for listener in list(_operations)]
    for context in contexts:
        context.__enter__()
    try:
        yield found
    except BaseException as error:
        for context in reversed(contexts):
            context.__exit__(type(error), error, error.__traceback__)
        raise
    else:
        for context in reversed(contexts):
            context.__exit__(None, None, None)


def publish_cache(kind: str, result: str) -> None:
    for listener in list(_caches):
        listener(kind, result)


def server(address: str) -> dict[str, str]:
    host = urlsplit(address).hostname
    return {} if host is None else {ZitadelAttributes.SERVER_ADDRESS: host}
