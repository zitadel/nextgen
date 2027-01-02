"""The parts that the web login and the MCP client share."""

from __future__ import annotations

from dataclasses import dataclass

from zitadel_auth.config.config import ZitadelAuthConfig
from zitadel_auth.credential.credential import (
    ZitadelCredential,
    ZitadelPublicCredential,
    ZitadelSecretCredential,
)
from zitadel_auth.dialect.dialect import ZitadelDialect, ZitadelV5Dialect
from zitadel_auth.failure.failure import config_invalid
from zitadel_auth.options import ZitadelAuthOptions
from zitadel_auth.port.port import ZitadelServices, create_services


@dataclass(frozen=True)
class ZitadelParts:
    services: ZitadelServices
    dialect: ZitadelDialect
    credential: ZitadelCredential


def create_parts(config: ZitadelAuthConfig, options: ZitadelAuthOptions) -> ZitadelParts:
    secret, client_id = config.client_secret, config.client_id or ""
    if secret is not None and options.credential is not None:
        raise config_invalid("clientSecret, credential")
    credential = options.credential or (
        ZitadelSecretCredential(client_id, secret)
        if secret is not None
        else ZitadelPublicCredential(client_id)
    )
    services = create_services(
        transport=options.transport,
        clock=options.clock,
        random=options.random,
        cache=options.cache,
        locker=options.locker,
        timeout=options.timeout,
        wait_until=options.wait_until,
    )
    return ZitadelParts(services, options.dialect or ZitadelV5Dialect(), credential)
