"""The whole of one application: login, sessions, guards and APIs."""

from __future__ import annotations

import logging
from collections.abc import Callable, Sequence
from dataclasses import replace
from typing import Any
from urllib.parse import urlencode, urljoin, urlsplit

from zitadel_auth.config.config import ZitadelAuthConfig, check_config, is_hosted
from zitadel_auth.credential.sealer import ZitadelSealer
from zitadel_auth.dialect.dialect import ZitadelPrincipal, ZitadelV4Dialect
from zitadel_auth.failure.failure import ZitadelAuthError, config_invalid
from zitadel_auth.grant.grant import ZitadelTokenClient, ZitadelTokenRenewer
from zitadel_auth.guard.guard import ZitadelGuard
from zitadel_auth.guard.guards import ZitadelGuardParts, ZitadelGuards, own_guard
from zitadel_auth.internal.text import host_of, is_secure_url
from zitadel_auth.jose.keyset import ZitadelKeySet
from zitadel_auth.login.login import ZitadelLogin, ZitadelLoginParts
from zitadel_auth.login.redirect import ZitadelAttemptCookie, login_page_url
from zitadel_auth.logout.logout import (
    ZitadelLogout,
    ZitadelLogoutParts,
    ZitadelLogoutReceiver,
)
from zitadel_auth.metadata.metadata import ZitadelDiscovery, ZitadelServerMetadata
from zitadel_auth.middleware.middleware import (
    ZitadelRouteHandler,
    ZitadelSessionMiddleware,
    check_receivers,
)
from zitadel_auth.options import ZitadelAuthOptions
from zitadel_auth.parts import create_parts
from zitadel_auth.permission.permission import (
    ZitadelAction,
    ZitadelAnswer,
    ZitadelObjectRef,
    ZitadelPermissions,
    ZitadelQuestion,
    ZitadelRoleDecider,
    ZitadelScopeDecider,
    ZitadelSubject,
    subject_kind,
)
from zitadel_auth.port.transport import Request, Response
from zitadel_auth.proof.dpop import ZitadelDPoPSender
from zitadel_auth.proof.signature import ZitadelProofSender
from zitadel_auth.proxy.proxy import ZitadelHostedProxy
from zitadel_auth.resource.resource import ZitadelProtectedResource, bind_permissions
from zitadel_auth.resource.verifier import (
    ZitadelLocalVerifier,
    ZitadelRemoteVerifier,
    ZitadelTokenFormVerifier,
)
from zitadel_auth.session.me import ZitadelMe
from zitadel_auth.session.session import (
    ZitadelSessions,
    ZitadelUserSession,
    ZitadelUserSessionSource,
)
from zitadel_auth.session.sources import (
    ZitadelCookieSession,
    ZitadelHostedSession,
    ZitadelStoredSession,
)
from zitadel_auth.token.token import ZitadelTokens

_log = logging.getLogger("zitadel_auth")


def _warn(error: Exception) -> None:
    # Only the code: the message of another error can hold a secret.
    _log.warning("zitadel_auth: %s", getattr(error, "code", "unknown"))


class ZitadelAuth:
    def __init__(
        self, config: ZitadelAuthConfig, options: ZitadelAuthOptions | None = None
    ) -> None:
        options = options or ZitadelAuthOptions()
        self.config = check_config(config)
        self.options = options
        leeway = 60 if self.config.leeway_seconds is None else self.config.leeway_seconds
        self._leeway = leeway
        self._check_metadata(options.server_metadata)
        self._check_consent_origins(options.consent_origins)
        check_receivers(options.logout_receivers or {})
        parts = create_parts(self.config, options)
        self.services, self.dialect, self.credential = (
            parts.services,
            parts.dialect,
            parts.credential,
        )
        self._discovery = ZitadelDiscovery(self.services)
        self._key_set: tuple[str, ZitadelKeySet] | None = None
        self._named: dict[str, ZitadelLocalVerifier] = {}
        self._login: ZitadelLogin | None = None
        self._source: ZitadelUserSessionSource | None = None
        self._web: tuple[ZitadelSessions, ZitadelLogin | None, ZitadelLogout] | None = None
        proof = self._proof_sender()
        client = ZitadelTokenClient(
            metadata=self.metadata,
            credential=self.credential,
            services=self.services,
            client_id=self.config.client_id or "",
        )
        self.token_client = (
            client.with_dpop(proof) if isinstance(proof, ZitadelDPoPSender) else client
        )
        sealer = ZitadelSealer(self.config.secrets) if self.config.secrets else None
        renewer = (
            None
            if sealer is None
            else ZitadelTokenRenewer(self.token_client, sealer, self.services)
        )
        self.tokens = ZitadelTokens(
            client=self.token_client,
            services=self.services,
            sealer=sealer,
            client_id=self.config.client_id or "",
            renewer=renewer,
            replaces_access_token=isinstance(self.dialect, ZitadelV4Dialect),
            issuer=self.config.issuer,
            proof=proof,
            login_url=self._resource_login_url,
            project_scopes=lambda projects: self.dialect.scopes(None, None, projects),
        )
        self.token_verifier = options.token_verifier or ZitadelTokenFormVerifier(
            ZitadelLocalVerifier(
                keys=self._keys,
                dialect=self.dialect,
                clock=self.services.clock,
                leeway_seconds=leeway,
                algorithms=options.algorithms,
            ),
            ZitadelRemoteVerifier(self.token_client, dialect=self.dialect),
        )
        self.permissions = ZitadelPermissions(
            [
                *([options.decider] if options.decider else []),
                ZitadelRoleDecider(),
                ZitadelScopeDecider(),
            ]
        )
        hosted = self._hosted_source()
        if hosted is not None:
            self._build_hosted(hosted)
        elif sealer is not None and renewer is not None:
            self._build_web(sealer, renewer)
        self._guards = ZitadelGuards(
            ZitadelGuardParts(
                sessions=self._web[0] if self._web else None,
                dialect=self.dialect,
                login=self._web[1] if self._web else None,
                verifier=self.token_verifier,
                permissions=self.permissions,
                clock=self.services.clock,
                leeway_seconds=leeway,
                mfa_acr_values=options.mfa_acr_values,
                login_path=None if hosted is None else self.config.login_path,
                sign_in=None if hosted is None else self.config.sign_in,
            )
        )

    @property
    def issuer(self) -> str:
        return self.config.issuer

    @property
    def cache(self) -> Any:
        return self.services.cache

    @property
    def clock(self) -> Any:
        return self.services.clock

    @property
    def sessions(self) -> ZitadelSessions:
        return self._need_web()[0]

    @property
    def login(self) -> ZitadelLogin:
        if self._login is None:
            web = self._web
            self._login = (web[1] if web else None) or ZitadelLogin(self._login_parts())
        return self._login

    @property
    def logout(self) -> ZitadelLogout:
        return self._need_web()[2]

    def me(self, session: ZitadelUserSession | None) -> ZitadelMe | None:
        hosted = self._web[0].hosted if self._web else None
        return None if hosted is None else hosted.me(session)

    @property
    def guards(self) -> ZitadelGuards:
        return self._guards

    @property
    def default_guard(self) -> ZitadelGuard:
        return self.options.default_guard or self._guards.login()

    @property
    def service_token_source(self) -> Callable[[], Any]:
        return lambda: self.tokens.service()

    def metadata(self) -> ZitadelServerMetadata:
        return self.options.server_metadata or self._discovery.discover(self.config.issuer)

    def ready(self) -> None:
        """Reads the metadata and the keys, so that a wrong setting shows at start."""
        if is_hosted(self.config):
            return
        self.metadata()
        self._keys().keys(None)

    def routes(self) -> Callable[[Request], Response]:
        sessions, login, logout = self._need_web()
        config, source, hosted = self.config, self._source, sessions.hosted
        receivers: dict[str, ZitadelLogoutReceiver] = {}
        if self.options.logout_receivers is not None:
            receivers = dict(self.options.logout_receivers)
        elif isinstance(source, ZitadelStoredSession) and source.index is not None:
            receivers = {"backchannel-logout": logout.back_channel()}
        proxy = None
        host: Callable[[Request], str] | None = None
        if hosted is not None:
            found = hosted
            host = lambda request: host_of(found.origin(request))  # noqa: E731
            proxy = ZitadelHostedProxy(
                hosted=hosted,
                server=config.issuer,
                app=config.redirect_url,
                login_path=config.login_path,
                client_address=self.options.client_address,
            ).fetch
        return ZitadelRouteHandler(
            redirect_url=config.redirect_url,
            login=login,
            logout=logout,
            receivers=receivers,
            host=host,
            proxy=proxy,
        ).handle

    def middleware(self) -> ZitadelSessionMiddleware:
        return ZitadelSessionMiddleware(self.sessions, self.dialect, instance=self.permissions)

    def client_address(self, request: Request) -> str | None:
        found = self.options.client_address
        return None if found is None else found(request)

    def resource(self, address: str, **options: Any) -> ZitadelProtectedResource:
        issuer = options.setdefault("issuer", self.config.issuer)
        if "verifier" not in options:
            options["verifier"] = self._verifier_for(issuer)
        resource = ZitadelProtectedResource(address, **options)
        bind_permissions(resource, self.permissions)
        own_guard(resource.guard(), self.permissions)
        return resource

    def can(
        self,
        principal: ZitadelPrincipal,
        subject: ZitadelSubject,
        *,
        object: ZitadelObjectRef | None = None,
        team: str | None = None,
    ) -> bool:
        """Whether the caller has a role or a scope, or may do an action."""
        return self.decide(principal, subject, object=object, team=team).allowed is True

    def decide(
        self,
        principal: ZitadelPrincipal,
        subject: ZitadelSubject,
        *,
        object: ZitadelObjectRef | None = None,
        team: str | None = None,
    ) -> ZitadelAnswer:
        return self.permissions.decide([ZitadelQuestion(principal, subject, object, team)])[0]

    def can_all(
        self,
        principal: ZitadelPrincipal,
        subject: ZitadelSubject,
        objects: Sequence[ZitadelObjectRef],
    ) -> bool:
        """Whether the answer is yes for every object; true for no object."""
        return all(one.allowed is True for one in self.decide_all(principal, subject, objects))

    def decide_all(
        self,
        principal: ZitadelPrincipal,
        subject: ZitadelSubject,
        objects: Sequence[ZitadelObjectRef],
    ) -> list[ZitadelAnswer]:
        return self.permissions.decide(
            [ZitadelQuestion(principal, subject, one) for one in objects]
        )

    def can_answer(self, action: ZitadelAction) -> bool:
        return self.permissions.can_answer(subject_kind(action))

    def _keys(self) -> Any:
        given = self.options.signing_keys
        if given is not None:
            return _GivenKeys(given)
        self._key_set = self._follow(self._key_set, self.metadata)
        return self._key_set[1]

    def _follow(
        self,
        current: tuple[str, ZitadelKeySet] | None,
        metadata: Callable[[], ZitadelServerMetadata],
    ) -> tuple[str, ZitadelKeySet]:
        """The keys that there are stay in use while the metadata cannot be read, and until a
        new address has returned a usable set."""
        try:
            url = metadata().keys_url
        except Exception as cause:
            refused = isinstance(cause, ZitadelAuthError) and cause.code != "server_unavailable"
            if current is None or refused:
                raise
            return current
        if url is None:
            raise ZitadelAuthError("server_refused")
        if current is not None and current[0] == url:
            return current
        made = ZitadelKeySet(url, self.services)
        if current is not None:
            made._take_over(current[1])
        return url, made

    def _verifier_for(self, issuer: str) -> Any:
        """Another issuer has its own keys, and never gets the credential of this application."""
        if issuer == self.config.issuer or self.options.token_verifier is not None:
            return self.token_verifier
        found = self._named.get(issuer)
        if found is None:
            held: tuple[str, ZitadelKeySet] | None = None

            def keys() -> ZitadelKeySet:
                nonlocal held
                held = self._follow(held, lambda: self._discovery.discover(issuer))
                return held[1]

            found = self._named.setdefault(
                issuer,
                ZitadelLocalVerifier(
                    keys=keys,
                    dialect=self.dialect,
                    clock=self.services.clock,
                    leeway_seconds=self._leeway,
                    algorithms=self.options.algorithms,
                ),
            )
        return found

    def _proof_sender(self) -> ZitadelProofSender | None:
        if self.options.dpop is None:
            return self.options.proof_sender
        if self.options.proof_sender is not None:
            raise config_invalid("proofSender")
        return ZitadelDPoPSender(self.options.dpop, clock=self.services.clock)

    def _resource_login_url(self, resource: str) -> str | None:
        if self.config.redirect_url is None or is_hosted(self.config):
            return None
        query = urlencode({"resource": str(resource)})
        return f"{urljoin(self.config.redirect_url, 'login')}?{query}"

    def _check_metadata(self, metadata: ZitadelServerMetadata | None) -> None:
        if metadata is None:
            return
        if (
            metadata.issuer != self.config.issuer
            or not is_secure_url(metadata.token_endpoint or "")
            or (metadata.keys_url is None and self.options.signing_keys is None)
        ):
            raise config_invalid("serverMetadata")

    def _check_consent_origins(self, origins: Sequence[str]) -> None:
        for one in origins:
            parts = urlsplit(str(one))
            if (
                parts.scheme != "https"
                or not parts.hostname
                or "@" in parts.netloc
                or parts.path not in ("", "/")
                or parts.query
                or parts.fragment
            ):
                raise config_invalid("consentOrigins")

    def _hosted_source(self) -> ZitadelHostedSession | None:
        config, services = self.config, self.services
        source: Any = self.options.session_source
        if source is None and is_hosted(config):
            assert config.project_id and config.project_secret
            source = ZitadelHostedSession(
                project_id=config.project_id,
                project_secret=config.project_secret,
                transport=services.transport,
                clock=services.clock,
            )
        if not isinstance(source, ZitadelHostedSession):
            return None
        redirect = config.redirect_url
        return source.for_server(
            config.issuer,
            redirect is not None and redirect.startswith("http:"),
            timeout=config.proxy_timeout,
            per_request_origin=True if redirect is None else None,
            trust_forwarded_headers=True if config.trust_forwarded_headers else None,
        )

    def _build_hosted(self, source: ZitadelHostedSession) -> None:
        config = self.config
        self._source = source

        def login_url(team: str | None, origin: str | None) -> str | None:
            base = config.redirect_url or origin
            sign_in = config.sign_in
            options = replace(sign_in, team_id=team or "") if sign_in else None
            if options is None and team:
                from zitadel_auth.config.config import ZitadelSignInOptions

                options = ZitadelSignInOptions(team_id=team)
            page = login_page_url(config.login_path or "/login", "http://app.invalid/", options)
            return None if base is None else urljoin(base, page)

        sessions = ZitadelSessions(source=source, clock=self.services.clock, login_url=login_url)
        logout = ZitadelLogout(
            ZitadelLogoutParts(
                config=config,
                services=self.services,
                metadata=self.metadata,
                keys=self._keys,
                sessions=sessions,
                token_client=self.token_client,
                algorithms=_tuple(self.options.algorithms),
                warn=_warn,
            )
        )
        self._web = (sessions, None, logout)

    def _build_web(self, sealer: ZitadelSealer, renewer: ZitadelTokenRenewer) -> None:
        config, services = self.config, self.services
        assert config.lifetime and config.redirect_url
        redirect = config.redirect_url
        secure = redirect.startswith("https:")
        source: ZitadelUserSessionSource = self.options.session_source or ZitadelCookieSession(
            sealer=sealer, lifetime=config.lifetime, clock=services.clock, secure=secure
        )
        self._source = source

        def login_url(team: str | None, origin: str | None) -> str:
            url = urljoin(redirect, "login")
            return url if team is None else f"{url}?{urlencode({'team': team})}"

        sessions = ZitadelSessions(
            source=source,
            renewer=renewer,
            clock=services.clock,
            locker=services.locker,
            timeout=services.timeout,
            login_url=login_url,
        )
        login_parts = self._login_parts()
        login_parts.sessions = sessions
        login_parts.attempts = ZitadelAttemptCookie(sealer, services.clock, secure)
        logout = ZitadelLogout(
            ZitadelLogoutParts(
                config=config,
                services=services,
                metadata=self.metadata,
                keys=self._keys,
                sessions=sessions,
                sealer=sealer,
                token_client=self.token_client,
                algorithms=_tuple(self.options.algorithms),
                index=source.index if isinstance(source, ZitadelStoredSession) else None,
                warn=_warn,
            )
        )
        self._web = (sessions, ZitadelLogin(login_parts), logout)

    def _login_parts(self) -> ZitadelLoginParts:
        return ZitadelLoginParts(
            config=self.config,
            services=self.services,
            dialect=self.dialect,
            token_client=self.token_client,
            algorithms=self.options.algorithms,
            metadata=self.metadata,
            keys=self._keys,
            steps=self.options.authorize_steps,
            hooks=self.options.login_hooks,
            mfa_acr_values=self.options.mfa_acr_values,
        )

    def _need_web(self) -> tuple[ZitadelSessions, ZitadelLogin | None, ZitadelLogout]:
        if self._web is None:
            raise config_invalid("redirectUrl")
        return self._web


class _GivenKeys:
    def __init__(self, keys: Sequence[Any]) -> None:
        self._keys = list(keys)

    def keys(self, kid: str | None = None) -> list[Any]:
        return self._keys


def _tuple(value: Any) -> Any:
    return None if value is None else tuple(value)
