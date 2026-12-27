---
name: zitadel-auth-symfony
description: Add ZITADEL login, logout, access control, API and MCP server protection to a Symfony application with the zitadel/auth-symfony bundle. Use when writing Symfony code that authenticates users or checks access tokens of ZITADEL.
---

# Zitadel auth for Symfony

## Rules

- Use this bundle and do not write your own authenticators, voters or token checks. It connects `zitadel/auth` to the Security component.
- Settings are `zitadel:` in `config/packages/zitadel.yaml`, from `ZITADEL_*` variables in `.env`. Never print or commit their values. Check them with `php bin/console zitadel:check`.
- Web login needs `redirect_url`, `secret`, `session_idle` and `session_max`: set all four or none.
- The session firewall must be `stateless: true`. Never add a `provider` or a PHP session for it.
- Logout is `POST /auth/logout` with `_csrf_token` for the token ID `logout`.
- ZITADEL roles are not Symfony roles. Ask for `zitadel.role:<name>`, not `ROLE_<NAME>`.
- The cache pool must be shared by all processes, because it stops replayed messages.

## Connect

1. Add `Zitadel\Auth\Symfony\ZitadelBundle` to `config/bundles.php`.
2. Import `@ZitadelBundle/config/routes.php`.
3. Write `config/packages/zitadel.yaml`.
4. Configure a firewall as follows. All five lines are needed.
5. Add `logout` to `framework.csrf_protection.stateless_token_ids`.

```yaml
security:
    firewalls:
        main:
            stateless: true
            custom_authenticators: [zitadel.authenticator.session]
            entry_point: zitadel.authenticator.session
            access_denied_handler: zitadel.access_denied_handler
            logout: { path: /auth/logout, enable_csrf: true }
```

## Protect

```php
#[IsGranted('IS_AUTHENTICATED_FULLY')]   // any user
#[IsGranted('zitadel.role:admin')]       // a role
#[IsGranted('zitadel.scope:orders:read')] // a scope
#[IsGranted('zitadel.mfa')]              // a stronger login
```

For an API, add an entry under `zitadel.resources`, use `zitadel.authenticator.<name>` on a stateless firewall, and add `access_control: [{ path: ^/api/, roles: IS_AUTHENTICATED_FULLY }]`. Without that rule, a request without a token reaches the controller. For an MCP server, inject `ZitadelMcpEndpointFactory`.

## More

- [README.md](README.md): settings, the full configuration, webhooks, replaced parts and tests with `loginWithZitadel`.
- [examples/web](examples/web/README.md): a runnable application.
- [The main library](../SKILL.md): API protection, permissions and MCP.

For DPoP (RFC 9449), name a `ZitadelDPoPChecker` service in the `proofs` of an API, and set the `dpop` option to send proofs. See `../docs/stolen-token-protection.md`.
