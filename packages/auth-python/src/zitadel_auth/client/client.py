"""Logs a user in at the authorization server of an MCP server, and calls it."""

from __future__ import annotations

import hashlib
import json
import logging
import math
import re
import secrets
from collections.abc import Callable, Iterator, Mapping, Sequence
from contextlib import contextmanager
from dataclasses import dataclass, replace
from typing import Any
from urllib.parse import parse_qsl, urlencode, urlsplit, urlunsplit

from zitadel_auth.auth import ZitadelAuth
from zitadel_auth.authorize.authorize import (
    ZitadelAuthorizeAnswer,
    ZitadelAuthorizeRequest,
    ZitadelIssuerStep,
    ZitadelPkceStep,
    ZitadelStateStep,
    random_value,
)
from zitadel_auth.client.address import checked_transport, is_private_address, resolve_host
from zitadel_auth.client.registration import (
    ZitadelFixedRegistration,
    ZitadelRegisteredClient,
    ZitadelRegistration,
)
from zitadel_auth.client.store import ZitadelMemoryTokenStore, ZitadelTokenStore
from zitadel_auth.credential.sealer import ZitadelSealer
from zitadel_auth.credential.token import ZitadelRefreshToken, ZitadelSecret
from zitadel_auth.failure.failure import ZitadelAuthError, ZitadelChallenge, config_invalid
from zitadel_auth.grant.grant import (
    ZitadelCodeGrant,
    ZitadelRefreshGrant,
    ZitadelServiceGrant,
    ZitadelTokenClient,
    ZitadelTokenSet,
)
from zitadel_auth.identifier.identifier import ZitadelClientId, ZitadelScope
from zitadel_auth.internal.text import LOOPBACK, b64url, is_secure_url, origin, to_json
from zitadel_auth.metadata.metadata import ZitadelServerMetadata, parse_server_metadata
from zitadel_auth.port.transport import Headers, Request, Response, urllib_transport

_ATTEMPT_SECONDS = 600
_RECORD_SECONDS = 30 * 86_400
_RESERVED_SCOPES = ("urn:zitadel:", "team:", "idp:")
_MAX_DOCUMENT = 1024 * 1024
_log = logging.getLogger("zitadel_auth")

Send = Callable[[Request], Response]
Record = dict[str, Any]


def _server_origin(entry: str) -> str:
    """The origin of an entry of ``app_client_servers``, which names nothing but a server."""
    url = urlsplit(entry)
    local = url.hostname in LOOPBACK
    if (
        not url.hostname
        or not (url.scheme == "https" or (url.scheme == "http" and local))
        or url.path not in ("", "/")
        or "@" in url.netloc
        or any(char in entry for char in "?#*")
    ):
        raise config_invalid("appClientServers")
    return origin(entry)


def _canonical(server: str) -> str:
    url = urlsplit(server)
    query = f"?{url.query}" if url.query else ""
    return f"{origin(server)}{url.path.removesuffix('/')}{query}"


def _without_default_port(address: str) -> str:
    url = urlsplit(address)
    port = {"https": ":443", "http": ":80"}.get(url.scheme, "")
    return urlunsplit(url._replace(netloc=url.netloc.removesuffix(port)))


def _covered(base: str, request: Request) -> None:
    """Refuses a request that is not below the server address."""
    root, target = urlsplit(base), urlsplit(request.url)
    under = (
        origin(request.url) == origin(base)
        and "@" not in target.netloc
        and not re.search(r"%2f|%5c|%2e|\\", target.path, re.I)
        and not {".", ".."} & set(target.path.split("/"))
        and (
            (target.path or "/") == (root.path or "/")
            or target.path.startswith(f"{root.path.removesuffix('/')}/")
        )
    )
    if not under:
        raise config_invalid("url")


def _challenge(response: Response) -> ZitadelChallenge | None:
    header = response.headers.get("www-authenticate")
    return None if header is None else ZitadelChallenge.parse(header)


def _authorized(request: Request, access: str) -> Request:
    headers = request.headers.copy()
    headers.set("authorization", f"Bearer {access}")
    return replace(request, headers=headers)


@dataclass(frozen=True, kw_only=True)
class ZitadelMcpClientOptions:
    registrations: Sequence[ZitadelRegistration] | None = None
    store: ZitadelTokenStore | None = None
    redirect_url: str | None = None
    scopes: Sequence[ZitadelScope] = ()
    server_scopes: Sequence[ZitadelScope] | None = None
    allowed_issuers: Sequence[str] | None = None
    max_step_ups: int = 2
    # The origins of the MCP servers, such as https://mcp.example.com, that get the client
    # ID and credential of the application. http is accepted on the own machine only.
    # It does not apply to ``registrations``.
    app_client_servers: Sequence[str] = ()


class ZitadelMcpClient:
    def __init__(self, auth: ZitadelAuth, options: ZitadelMcpClientOptions | None = None) -> None:
        options = options or ZitadelMcpClientOptions()
        redirect_url = options.redirect_url or auth.config.redirect_url
        url = urlsplit(str(redirect_url or ""))
        local = url.hostname in LOOPBACK
        if (
            not redirect_url
            or not url.hostname
            or "#" in redirect_url
            or (url.scheme != "https" and not local)
        ):
            raise config_invalid("redirectUrl")
        if options.registrations is not None and not options.registrations:
            raise config_invalid("registrations")
        self._app_servers = frozenset(map(_server_origin, options.app_client_servers))
        # Without secrets the values are sealed with a key of this process, so a store
        # that outlives it, or that other processes read, could not be opened again.
        shared = options.store is not None and not isinstance(
            options.store, ZitadelMemoryTokenStore
        )
        if shared and not auth.config.secrets:
            raise config_invalid("secrets")
        if options.store is None:
            _log.warning("zitadel_auth: config_invalid (store): tokens are kept in memory")
        self._auth = auth
        self._options = options
        self._redirect_url = str(redirect_url)
        self._store: ZitadelTokenStore = options.store or ZitadelMemoryTokenStore(
            auth.services.clock
        )
        config = auth.config
        self._registrations = tuple(options.registrations or ())
        # The application's own client is only for a server that the developer listed.
        self._app = (
            ZitadelFixedRegistration(
                issuer=config.issuer,
                client_id=ZitadelClientId.from_string(config.client_id or ""),
                credential=auth.credential,
            )
            if options.registrations is None
            else None
        )
        self._sealer = ZitadelSealer(
            config.secrets or (ZitadelSecret(b64url(secrets.token_bytes(32))),)
        )
        self._services = replace(
            auth.services, transport=lambda request, timeout: self._guarded(request)
        )

    def connect(self, server: str, *, owner: str) -> Send:
        """A function that calls the server as this user. Raises ``login_required``."""
        if not owner:
            raise config_invalid("owner")
        self._address(server)
        if self._grant(server, owner) is None:
            self._login(server, owner, self._probe(server), {})
        return lambda request: self._call(server, owner, request)

    def connect_service(self, server: str) -> Send:
        """A function that calls the server as the application itself."""
        self._address(server)
        held: dict[str, Any] = {}
        found = self._resource(server, self._probe(server))

        def token(rejected: str | None) -> str:
            nonlocal found
            soon = self._services.clock.now() + 30
            if held and held["token"] != rejected and held["until"] > soon:
                return str(held["token"])
            found = self._resource(server, None)
            _, tokens = self._token_client(found[0], server)
            granted = tokens.request(
                ZitadelServiceGrant(
                    scopes=[
                        *map(ZitadelScope.from_string, self._from_server(found[1])),
                        *self._options.scopes,
                    ],
                    resources=[server],
                )
            )
            held["token"] = granted.access_token.reveal()
            held["until"] = granted.expires_at or 0
            return str(held["token"])

        def send(request: Request) -> Response:
            _covered(server, request)
            first = token(None)
            response = self._guarded(_authorized(request, first))
            challenge = _challenge(response)
            error = None if challenge is None else challenge.error
            if response.status == 401 and error == "invalid_token":
                return self._guarded(_authorized(request, token(first)))
            if error in ("insufficient_scope", "insufficient_user_authentication"):
                raise ZitadelAuthError("permission_missing")
            return response

        return send

    def finish(self, request: Request, *, owner: str) -> str:
        """Handles the redirect back, and returns the server address."""
        params = dict(request.query)
        state = next(iter(params.get("state", [])), None)
        attempt = self._open(self._store.take(self._key("attempt", state))) if state else None
        if (
            state is None
            or attempt is None
            or attempt.get("verifier") is None
            or attempt["owner"] != owner
        ):
            raise ZitadelAuthError("callback_invalid")
        server = str(attempt["server"])
        metadata, _ = self._discover(attempt["issuer"])
        answer = ZitadelAuthorizeAnswer(
            params=params,
            state=state,
            verifier=attempt["verifier"],
            issuer=attempt["issuer"],
            issuer_required=metadata.authorization_response_iss_parameter_supported,
        )
        ZitadelStateStep().accept(answer)
        ZitadelIssuerStep().accept(answer)
        code = next(iter(params.get("code", [])), None)
        if "error" in params:
            raise ZitadelAuthError("login_refused")
        if not code:
            raise ZitadelAuthError("callback_invalid")
        client_id, tokens = self._token_client(attempt["issuer"], server)
        if client_id != attempt["clientId"]:
            raise ZitadelAuthError("callback_invalid")
        granted = tokens.request(
            ZitadelCodeGrant(
                code=code,
                verifier=attempt["verifier"],
                redirect_url=self._redirect_url,
                resources=[server],
            )
        )
        with self._locked(server, owner):
            self._save({k: v for k, v in attempt.items() if k != "verifier"}, granted)
        return server

    def _address(self, server: str) -> None:
        url = urlsplit(server)
        local = self._allowed_private(url.hostname or "")
        if not url.hostname or "#" in server or (url.scheme != "https" and not local):
            raise config_invalid("server")

    def _allowed_private(self, host: str) -> bool:
        allowed = self._auth.options.allowed_private_hosts or ()
        return host in allowed or f"[{host}]" in allowed

    def _guarded(self, request: Request) -> Response:
        """Every request of the client: https and a public address, unless the host is allowed."""
        url = urlsplit(request.url)
        host = url.hostname or ""
        transport = self._auth.services.transport
        timeout = self._services.timeout
        if self._allowed_private(host):
            return transport(request, timeout)
        literal = bool(re.fullmatch(r"[\d.]+", host)) or ":" in host
        if url.scheme != "https" or host == "localhost" or (literal and is_private_address(host)):
            raise ZitadelAuthError("server_refused")
        if self._auth.options.transport is None and transport is urllib_transport:
            return checked_transport(request, timeout)
        addresses = [host]
        if not literal:
            try:
                addresses = resolve_host(host)
            except OSError:
                # A name that does not resolve is refused, not trusted.
                raise ZitadelAuthError("server_refused") from None
            if not addresses or any(map(is_private_address, addresses)):
                raise ZitadelAuthError("server_refused")
        request.pinned_address = addresses[0]
        return transport(request, timeout)

    def _send(self, request: Request) -> Response:
        try:
            return self._guarded(request)
        except OSError:
            raise ZitadelAuthError("server_unavailable") from None

    def _json(self, url: str) -> dict[str, Any] | None:
        response = self._send(Request(url, "GET", Headers({"accept": "application/json"})))
        if not response.ok:
            return None
        if len(response.body) > _MAX_DOCUMENT:
            raise ZitadelAuthError("server_refused")
        try:
            found = json.loads(response.body)
        except (ValueError, RecursionError):
            return None
        return found if isinstance(found, dict) else None

    def _discover(self, issuer: str) -> tuple[ZitadelServerMetadata, list[str]]:
        path = urlsplit(issuer).path.removesuffix("/")
        base = origin(issuer)
        urls = [
            f"{base}/.well-known/{name}{path}"
            for name in ("oauth-authorization-server", "openid-configuration")
        ]
        if path:
            urls.append(f"{base}{path}/.well-known/openid-configuration")
        for url in urls:
            document = self._json(url)
            if document is None:
                continue
            methods = document.get("code_challenge_methods_supported")
            if not isinstance(methods, list) or "S256" not in methods:
                break
            scopes = document.get("scopes_supported")
            return parse_server_metadata(document, issuer), list(scopes or ())
        raise ZitadelAuthError("server_refused")

    def _client(self, metadata: ZitadelServerMetadata, server: str) -> ZitadelRegisteredClient:
        registrations: Sequence[ZitadelRegistration] = self._registrations
        if self._app is not None and origin(server) in self._app_servers:
            registrations = (self._app,)
        for registration in registrations:
            found = registration.client(metadata)
            if found is not None:
                return found
        raise ZitadelAuthError("server_refused")

    def _token_client(self, issuer: str, server: str) -> tuple[str, ZitadelTokenClient]:
        metadata, _ = self._discover(issuer)
        client = self._client(metadata, server)
        return client.client_id, ZitadelTokenClient(
            metadata=lambda: metadata,
            credential=client.credential,
            services=self._services,
            client_id=client.client_id,
        )

    def _probe(self, server: str) -> ZitadelChallenge | None:
        return _challenge(self._send(Request(server, "GET", Headers())))

    def _resource(self, server: str, challenge: ZitadelChallenge | None) -> tuple[str, list[str]]:
        base = origin(server)
        path = urlsplit(server).path
        known = f"{base}/.well-known/oauth-protected-resource"
        named = None if challenge is None else challenge.resource_metadata
        lookups = (
            [(named, server)]
            if named
            else [(f"{known}{'' if path == '/' else path}", server), (known, base)]
        )
        for url, expected in lookups:
            if not is_secure_url(url) and not self._allowed_private(urlsplit(url).hostname or ""):
                raise ZitadelAuthError("server_refused")
            document = self._json(url)
            if document is None:
                continue
            resource = document.get("resource")
            if not isinstance(resource, str) or _without_default_port(
                resource
            ) != _without_default_port(expected):
                break
            issuers = document.get("authorization_servers") or []
            allowed = self._options.allowed_issuers
            issuer = next(
                (
                    one
                    for one in issuers
                    if isinstance(one, str) and (allowed is None or one in allowed)
                ),
                None,
            )
            if issuer is None:
                raise ZitadelAuthError("issuer_not_allowed")
            return issuer, list(document.get("scopes_supported") or ())
        raise ZitadelAuthError("server_refused")

    def _from_server(self, *lists: Any) -> list[str]:
        accepted = (
            None
            if self._options.server_scopes is None
            else [str(s) for s in self._options.server_scopes]
        )
        words = [
            word
            for one in lists
            if isinstance(one, list | tuple)
            for entry in one
            if isinstance(entry, str)
            for word in entry.split()
        ]
        return [
            scope
            for scope in words
            if (
                scope in accepted
                if accepted is not None
                else not scope.lower().startswith(_RESERVED_SCOPES)
            )
        ]

    def _login(
        self,
        server: str,
        owner: str,
        challenge: ZitadelChallenge | None,
        earlier: Mapping[str, Any],
    ) -> Any:
        """Always raises ``login_required`` with the address to open."""
        issuer, resource_scopes = self._resource(server, challenge)
        metadata, supported = self._discover(issuer)
        if metadata.authorization_endpoint is None:
            raise ZitadelAuthError("server_refused")
        client_id = self._client(metadata, server).client_id
        asked = None if challenge is None else challenge.scope
        scopes = list(
            dict.fromkeys(
                [
                    *self._from_server(
                        earlier.get("scopes"), resource_scopes if asked is None else asked
                    ),
                    *(str(s) for s in self._options.scopes),
                    *(["offline_access"] if "offline_access" in supported else []),
                ]
            )
        )
        random = self._services.random
        prepared = ZitadelStateStep(random).prepare(ZitadelAuthorizeRequest())
        prepared = ZitadelPkceStep(random).prepare(prepared)
        state = prepared.state or random_value(random)
        attempt: Record = {
            "owner": owner,
            "server": server,
            "issuer": issuer,
            "clientId": client_id,
            "scopes": scopes,
            "verifier": prepared.verifier,
        }
        if earlier.get("stepUps") is not None:
            attempt["stepUps"] = earlier["stepUps"]
        self._keep(owner, self._key("attempt", state), attempt, _ATTEMPT_SECONDS)
        url = urlsplit(metadata.authorization_endpoint)
        values = dict(parse_qsl(url.query, keep_blank_values=True))
        values.update((k, v) for k, v in prepared.params if k != "nonce")
        values.update(
            response_type="code",
            client_id=client_id,
            redirect_uri=self._redirect_url,
            resource=server,
        )
        if scopes:
            values["scope"] = " ".join(scopes)
        if challenge is not None and challenge.acr_values:
            values["acr_values"] = " ".join(challenge.acr_values)
        if challenge is not None and challenge.max_age_seconds is not None:
            values["max_age"] = str(challenge.max_age_seconds)
        login_url = urlunsplit(url._replace(query=urlencode(values)))
        raise ZitadelAuthError("login_required", login_url=login_url)

    def _call(self, server: str, owner: str, request: Request) -> Response:
        _covered(server, request)

        def send(grant: Record) -> Response:
            return self._guarded(_authorized(request, grant["access"]))

        grant = self._grant(server, owner)
        if grant is None:
            return self._login(server, owner, None, {})  # type: ignore[no-any-return]
        expires = grant.get("expires")
        if expires is not None and expires <= self._services.clock.now() + 30:
            grant = self._renew(server, owner, grant)
        response = send(grant)
        challenge = _challenge(response)
        error = None if challenge is None else challenge.error
        if response.status == 401 and error == "invalid_token":
            response = send(self._renew(server, owner, grant))
        elif response.status == 403 and error == "insufficient_scope":
            step_ups = grant.get("stepUps", 0) + 1
            if step_ups > self._options.max_step_ups:
                raise ZitadelAuthError("permission_missing")
            self._count(server, owner, step_ups)
            self._login(
                server, owner, challenge, {"scopes": grant.get("scopes"), "stepUps": step_ups}
            )
        elif response.status == 401 and error == "insufficient_user_authentication":
            self._login(server, owner, challenge, grant)
        elif response.ok and grant.get("stepUps"):
            self._count(server, owner, None)
        return response

    @contextmanager
    def _locked(self, server: str, owner: str) -> Iterator[None]:
        seconds = math.ceil(self._services.timeout) * 2
        key = self._key("token", owner, _canonical(server))
        with self._services.locker.lock(key, lease_seconds=seconds, wait_seconds=seconds):
            yield

    def _count(self, server: str, owner: str, step_ups: int | None) -> None:
        with self._locked(server, owner):
            current = self._grant(server, owner)
            if current is not None:
                current.pop("stepUps", None)
                if step_ups is not None:
                    current["stepUps"] = step_ups
                self._put(current)

    def _renew(self, server: str, owner: str, old: Record) -> Record:
        renewed: Record | None = None
        with self._locked(server, owner):
            current = self._grant(server, owner)
            if current is None or current["access"] != old["access"]:
                renewed = current
            elif current.get("refresh") is not None:
                try:
                    client_id, tokens = self._token_client(current["issuer"], server)
                    if client_id == current["clientId"]:
                        refresh = ZitadelRefreshToken(current["refresh"])
                        granted = tokens.request(ZitadelRefreshGrant(refresh, resources=[server]))
                        renewed = self._save(current, granted)
                except ZitadelAuthError as error:
                    if error.code != "server_refused" or error.server_error is None:
                        raise
        if renewed is not None:
            return renewed
        return self._login(  # type: ignore[no-any-return]
            server, owner, None, {"scopes": old.get("scopes")}
        )

    def _keep(self, owner: str, key: str, record: Record, life_seconds: float) -> None:
        sealed = self._seal(record)
        if isinstance(self._store, ZitadelMemoryTokenStore):
            self._store._put_owned(owner, key, sealed, life_seconds)
            return
        self._store.put(key, sealed, life_seconds)

    def _key(self, *parts: str) -> str:
        text = "\0".join(parts).encode("utf-8", "surrogatepass")
        return f"zitadel:mcp:{hashlib.sha256(text).hexdigest()}"

    def _seal(self, value: Record) -> str:
        return self._sealer.seal("mcp-client", to_json(value))

    def _open(self, sealed: str | None) -> Record | None:
        plain = None if sealed is None else self._sealer.open("mcp-client", sealed)
        return None if plain is None else json.loads(plain)

    def _grant(self, server: str, owner: str) -> Record | None:
        key = self._key("token", owner, _canonical(server))
        found = self._open(self._store.get(key))
        return None if found is None or found.get("access") is None else found

    def _put(self, grant: Record) -> None:
        key = self._key("token", grant["owner"], _canonical(grant["server"]))
        self._keep(grant["owner"], key, grant, _RECORD_SECONDS)

    def _save(self, record: Record, tokens: ZitadelTokenSet) -> Record:
        now = self._services.clock.now()
        grant = {**record, "access": tokens.access_token.reveal()}
        if tokens.refresh_token is not None:
            grant["refresh"] = tokens.refresh_token.reveal()
        grant["expires"] = math.floor(
            now + 3600 if tokens.expires_at is None else tokens.expires_at
        )
        self._put(grant)
        return grant
