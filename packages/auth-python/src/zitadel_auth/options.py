"""What an application can replace."""

from __future__ import annotations

from collections.abc import Callable, Mapping, Sequence
from dataclasses import dataclass

from zitadel_auth.authorize.authorize import ZitadelAuthorizeStep
from zitadel_auth.credential.credential import ZitadelCredential
from zitadel_auth.dialect.dialect import ZitadelDialect, ZitadelTokenVerifier
from zitadel_auth.guard.guard import ZitadelGuard
from zitadel_auth.jose.jose import ZitadelAlgorithm, ZitadelPublicKey, ZitadelSigner
from zitadel_auth.login.login import ZitadelLoginHook
from zitadel_auth.logout.logout import ZitadelLogoutReceiver
from zitadel_auth.metadata.metadata import ZitadelServerMetadata
from zitadel_auth.permission.permission import ZitadelDecider
from zitadel_auth.port.port import ZitadelCache, ZitadelClock, ZitadelLocker
from zitadel_auth.port.transport import Request, Transport
from zitadel_auth.proof.signature import ZitadelProofSender
from zitadel_auth.session.session import ZitadelUserSessionSource


@dataclass(frozen=True, kw_only=True)
class ZitadelAuthOptions:
    transport: Transport | None = None
    """The MCP client gives your transport the address that it checked in
    ``Request.pinned_address``. Connect to it and follow no redirect."""
    timeout: float = 10.0
    clock: ZitadelClock | None = None
    random: Callable[[int], bytes] | None = None
    wait_until: Callable[[Callable[[], object]], None] | None = None
    client_address: Callable[[Request], str | None] | None = None
    cache: ZitadelCache | None = None
    locker: ZitadelLocker | None = None
    session_source: ZitadelUserSessionSource | None = None
    credential: ZitadelCredential | None = None
    algorithms: Sequence[ZitadelAlgorithm] | None = None
    authorize_steps: Sequence[ZitadelAuthorizeStep] = ()
    proof_sender: ZitadelProofSender | None = None
    dpop: ZitadelSigner | None = None
    login_hooks: Sequence[ZitadelLoginHook] = ()
    logout_receivers: Mapping[str, ZitadelLogoutReceiver] | None = None
    token_verifier: ZitadelTokenVerifier | None = None
    decider: ZitadelDecider | None = None
    default_guard: ZitadelGuard | None = None
    dialect: ZitadelDialect | None = None
    mfa_acr_values: Sequence[str] = ("mfa",)
    server_metadata: ZitadelServerMetadata | None = None
    signing_keys: Sequence[ZitadelPublicKey] | None = None
    allowed_private_hosts: Sequence[str] | None = None
    consent_origins: Sequence[str] = ()
    """Other https origins, besides the login server, whose consent page may be offered
    to the user (see ``ZitadelMcpEndpoint.ask_consent``)."""
