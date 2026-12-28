# zitadel/auth-symfony

Login, sessions, logout, access control and API protection with ZITADEL for Symfony. It connects the library `zitadel/auth` to Symfony and its Security component, and adds no token checks of its own.

This package is not released.

## Requirements

- PHP 8.5 with `ext-hash` and `ext-openssl`
- Symfony 7.4 or 8.1 and later, with SecurityBundle
- A cache pool that all processes share, such as the default `cache.app` on the file system or on Redis. Do not use an array pool in production.
- With more than one server, a lock store that all servers share (`framework.lock`)
- `symfony/security-csrf` for the logout form, and `mcp/sdk` for an MCP server

## Setup

Register the bundle in `config/bundles.php`:

```php
Zitadel\Auth\Symfony\ZitadelBundle::class => ['all' => true],
```

The logout form has a CSRF token. Name its ID in `config/packages/framework.yaml`, so the token needs no PHP session:

```yaml
framework:
    csrf_protection:
        stateless_token_ids: ['logout']
```

Import the routes in `config/routes.yaml`:

```yaml
zitadel:
    resource: '@ZitadelBundle/config/routes.php'
```

Set the library up in `config/packages/zitadel.yaml`:

```yaml
zitadel:
    issuer: '%env(ZITADEL_ISSUER)%'
    client_id: '%env(ZITADEL_CLIENT_ID)%'
    client_secret: '%env(ZITADEL_CLIENT_SECRET)%'
    redirect_url: '%env(ZITADEL_REDIRECT_URL)%'
    secret: '%env(ZITADEL_SECRET)%'
    session_idle: '%env(ZITADEL_SESSION_IDLE)%'
    session_max: '%env(ZITADEL_SESSION_MAX)%'
```

Leave out `client_secret` for a public client. The last four settings belong to web login: set all of them, or none for an application that only protects an API. `secret` has at least 32 bytes, and commas separate several secrets. The session times are whole seconds and have no default. A value that is set and empty is refused.

Add the firewall in `config/packages/security.yaml`:

```yaml
security:
    firewalls:
        main:
            stateless: true
            custom_authenticators: [zitadel.authenticator.session]
            entry_point: zitadel.authenticator.session
            access_denied_handler: zitadel.access_denied_handler
            logout:
                path: /auth/logout
                enable_csrf: true
    access_control:
        - { path: '^/account', roles: IS_AUTHENTICATED_FULLY }
```

The firewall must be stateless: the session lives in the encrypted cookie of the library, not in the PHP session.

The settings are checked at first use, so `cache:clear` works without them. Check them in your deploy pipeline:

```sh
php bin/console zitadel:check
```

## Routes

| Route | Purpose |
| --- | --- |
| `GET /auth/login` | Starts a login. `?return_to=/path` returns there. |
| `GET /auth/callback` | The path of `redirect_url`. For another path, set `callback_path` too. |
| `POST /auth/logout` | Logs out. The form sends `_csrf_token` for the token ID `logout`. |
| `GET /auth/logout/callback` | The return from ZITADEL after a logout. |
| `POST /auth/backchannel-logout` | Logout messages of ZITADEL. |
| `/__nextgen/*` | The proxy of the hosted login. |
| `/.well-known/oauth-authorization-server/__nextgen/oauth/{project}` | The metadata of the OAuth issuer, in hosted mode. |

The routes are next to the callback. With a callback outside `/auth/`, the paths move with it.

## Hosted mode

Set `url`, `project_id` and `project_secret`, and no `client_id`. The login page is then your own page at `login_path`, `/login` by default, and it needs `PUBLIC_ACCESS`. The keys `sign_in`, `trust_forwarded_headers` and `proxy_timeout` are optional. Read [hosted mode](../docs/web-components.md).

```yaml
zitadel:
    url: '%env(ZITADEL_URL)%'
    project_id: '%env(ZITADEL_PROJECT_ID)%'
    project_secret: '%env(ZITADEL_PROJECT_SECRET)%'
```

The login page, `/__nextgen/` and `/.well-known/` need `PUBLIC_ACCESS` in `access_control`. A guest of a protected page goes to the login page. This controller keeps signed-in users away from the login page, and it reads the own data of a user:

```php
use Symfony\Component\HttpFoundation\RedirectResponse;
use Symfony\Component\HttpFoundation\Request;
use Symfony\Component\HttpFoundation\Response;
use Zitadel\Auth\Login\ZitadelRedirect;
use Zitadel\Auth\Symfony\ZitadelRequestAdapter;
use Zitadel\Auth\ZitadelAuth;

final readonly class AccountController
{
    public function __construct(private ZitadelAuth $auth, private ZitadelRequestAdapter $adapter) {}

    public function login(Request $request): Response
    {
        $decision = $this->auth->guards->signedOut('/')->decide($this->adapter->toPsr($request));
        if ($decision instanceof ZitadelRedirect) {
            return new RedirectResponse($decision->location->toRawString());
        }

        return new Response('<!-- your login page with the web components -->');
    }

    public function profile(Request $request): Response
    {
        return new Response(json_encode($this->auth->me($this->adapter->toPsr($request))?->profile(), JSON_THROW_ON_ERROR));
    }
}
```

## Access control

A controller receives the caller as `ZitadelPrincipal`, or `?ZitadelPrincipal` on a public page. A session does not authenticate a write from another origin, so a protected route answers 403. `getUser()` returns a `ZitadelUser` with `ROLE_USER`, or `ROLE_SERVICE` for a service. ZITADEL roles do not become Symfony roles. Ask for them with these attributes in `#[IsGranted]`, `isGranted()` or `access_control`:

| Attribute | Subject |
| --- | --- |
| `zitadel.role:<role>` | a team ID, for that team. Else the team of the user. |
| `zitadel.scope:<scope>` | |
| `zitadel.action:<action>` | a `ZitadelObjectRef` |
| `zitadel.mfa`, `zitadel.step_up:<name>` | the name of an entry of `assurances` |
| `zitadel.no_actor` | |

```php
#[IsGranted('zitadel.role:admin', subject: 'team')]
public function team(string $team): Response
```

A refusal has the status and the headers of the library: 401 for a stronger login, 403 for a missing permission, and 503 when the decision point does not answer.

`zitadel.action:` needs a decision point. Set `authzen.endpoint` for an AuthZEN server, or `decider` for your own service.

## Protect an API

Each entry of `resources` gives a service and an authenticator for bearer tokens:

```yaml
zitadel:
    resources:
        orders:
            url: https://api.example.com
            scopes: [orders:read]
```

```yaml
security:
    firewalls:
        api:
            pattern: ^/api/
            stateless: true
            custom_authenticators: [zitadel.authenticator.orders]
            entry_point: zitadel.authenticator.orders
            access_denied_handler: zitadel.access_denied_handler
    access_control:
        - { path: ^/api/, roles: IS_AUTHENTICATED_FULLY }
```

Keep the `access_control` rule. The authenticator checks only a request that carries a token. Without the rule, a request without a token reaches your controller.

Put the `api` firewall before the `main` firewall. Import `@ZitadelBundle/config/metadata.php` to publish the metadata of the resources (RFC 9728). The settings of an entry are `url`, `audiences`, `roles`, `scopes`, `callers` (`user`, `service`), `proofs` (service IDs of proof checkers), `remote`, `problem_details` and `token_type`.

## Signed requests and webhooks

A signed message is accepted once. The library remembers it in the pool `replay_cache`, which is the pool of `cache` by default. All servers must share this pool.

The service `ZitadelReplayGuard` can be autowired into your own `ZitadelHttpSignatureChecker` or `ZitadelDPoPChecker`. Name that service in `proofs`. To send DPoP proofs (RFC 9449), set the `dpop` option of the service in `options`. See [stolen token protection](../docs/stolen-token-protection.md).

With a signing key, the bundle has a `ZitadelWebhookVerifier` service for webhook calls of ZITADEL:

```yaml
zitadel:
    webhook:
        signing_key: '%env(ZITADEL_WEBHOOK_KEY)%'
```

Set `webhook.decrypter` to the ID of a `ZitadelDecrypterInterface` service for encrypted bodies. `verify()` takes a PSR-7 request, so convert the request with `ZitadelRequestAdapter::toPsrWithBody()`.

## MCP server

To secure an MCP server (scopes, visibility, policies and a checklist), read the [guide](https://github.com/zitadel/nextgen/blob/main/packages/auth-php/docs/mcp.md).

Install `mcp/sdk`, and inject `ZitadelMcpEndpointFactory`. `create()` returns the PSR-15 middleware for the transport of the server. The endpoint answers 403 to a browser page of another origin. Name further origins of browser clients:

```yaml
zitadel:
    mcp:
        origins: ['https://app.example.com']
        visible_to_everyone: false
```

A caller without a token may list the entries that are public or have no rule and no mapping; pass `anonymousListing: false` to turn that off, or `visibleToEveryone: true`, or set `mcp.visible_to_everyone`, to list every entry to every caller who can list.

## Your user class

Set `user_factory` to a service that implements `ZitadelUserFactoryInterface`. It runs for every authenticated request, and an `AuthenticationException` refuses the caller.

## Replace a part

The settings `http_client` (PSR-18), `cache` (PSR-6), `lock`, `session_store`, `session_source`, `options` and `decider` take service IDs. A client of your own must not follow redirects and must have a time limit. Back-channel logout needs a session store:

```yaml
zitadel:
    session_store: Zitadel\Auth\Symfony\Port\ZitadelSymfonySessionStore
```

A service that implements `ZitadelLoginHookInterface` or `ZitadelAuthorizeStepInterface` is added to every login with autoconfiguration.

## Test your application

```php
use Zitadel\Auth\Symfony\Testing\InteractsWithZitadel;

final class OrdersTest extends WebTestCase
{
    use InteractsWithZitadel;

    public function testAnAdminSeesTheOrders(): void
    {
        $client = self::createClient();
        self::loginWithZitadel($client, 'ada', roles: ['admin'], team: 'acme');
        $client->request('GET', '/admin');

        self::assertResponseIsSuccessful();
    }
}
```

No request goes over the network. The trait needs `symfony/browser-kit` and the settings of web login, which can be test values.

## Example

[examples/web](examples/web/README.md) is a small application with login, a protected page and logout. `make serve` in that folder runs it against a mock login server.

## Development

- `composer test`: the unit tests.
- `composer spec`: the end-to-end tests. They need Docker.
- `composer lint`: PHPStan (level 10) and the PHP-CS-Fixer check.
