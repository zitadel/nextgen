# MCP

The MCP classes need `mcp/sdk` 0.10. This page first shows how to secure an MCP server. The MCP client and reference content follow.

## Secure an MCP server

An MCP server is a tool server for AI agents. `ZitadelMcpEndpoint` is PSR-15 middleware in front of the transport of `mcp/sdk`. It checks the `Host` and the `Origin`, checks every token, and applies the access rule that each tool, prompt or resource has in its `_meta`.

## What you need

- PHP 8.5, `zitadel/auth` and `mcp/sdk` 0.10.
- A ZITADEL application with a client ID and a client secret or key, in the configuration of `ZitadelAuth`.
- The public address of the server, for example `https://mcp.example.com/mcp`.
- A cache and a locker that all processes and servers share.
- A decider, such as an AuthZEN server, only for fine-grained authorization.

## Add authentication

Give the endpoint the same registry as the server.

```php
use Mcp\Schema\Tool;
use Mcp\Server\Capability\Registry;
use Mcp\Server\Server;
use Mcp\Server\Transport\StreamableHttpTransport;
use Nyholm\Psr7\Factory\Psr17Factory;
use Psr\Http\Message\ResponseInterface;
use Psr\Http\Message\ServerRequestInterface;
use Zitadel\Auth\Policy;
use Zitadel\Auth\Dialect\ZitadelPrincipalKind;
use Zitadel\Auth\Identifier\ZitadelAudience;
use Zitadel\Auth\Identifier\ZitadelResourceUrl;
use Zitadel\Auth\Policy\ZitadelPolicy;
use Zitadel\Auth\Policy\ZitadelMcpEndpoint;
use Zitadel\Auth\ZitadelAuth;

function mcp(ZitadelAuth $auth, ServerRequestInterface $request, Psr17Factory $factory): ResponseInterface
{
    $registry = new Registry();
    $registry->registerTool(
        new Tool(
            'delete_todo',
            title: null,
            inputSchema: ['type' => 'object', 'properties' => ['id' => ['type' => 'string']], 'required' => ['id']],
            description: 'Deletes a todo.',
            annotations: null,
            meta: Policy\scopes('todos:delete'),
        ),
        static fn(string $id): string => 'Deleted ' . $id,
    );
    $endpoint = new ZitadelMcpEndpoint(
        $auth,
        $registry,
        new ZitadelResourceUrl('https://mcp.example.com/mcp'),
        // ZITADEL v4 puts the project ID into `aud`.
        audiences: [new ZitadelAudience('98765')],
        callers: [ZitadelPrincipalKind::User, ZitadelPrincipalKind::Service],
    );
    if ($request->getUri()->getPath() === '/.well-known/oauth-protected-resource/mcp') {
        return $endpoint->metadata()->handle($request);
    }
    $server = Server::builder()->setServerInfo('todos', '1.0.0')->setRegistry($registry)->build();

    return $server->run(new StreamableHttpTransport(
        $request,
        $factory,
        $factory,
        middleware: [...StreamableHttpTransport::defaultMiddleware(), $endpoint],
    ));
}
```

The default of `callers` is `User`. A token that does not show a login of a person counts as a service and gets 403, so list `Service` when your tokens do not carry these claims.

`defaultMiddleware()` of the SDK only accepts loopback hosts. For a public host, give `CorsMiddleware` and `DnsRebindingProtectionMiddleware` with your host, as `examples/mcp` does. A server without `setSession` answers without sessions; give a session store when you need them.

`nyholm/psr7-server` adds a second `Host` header, and the endpoint accepts exactly one. Keep one before the transport: `$request->withHeader('Host', $request->getHeader('Host')[0] ?? '')`.

Serve `$endpoint->metadata()` at `/.well-known/oauth-protected-resource/<path>`, the RFC 9728 document. A 401 names its address, so a client finds the login server.

## Require scopes per tool

`scopes()`, `roles()` and `coaz()` in `Zitadel\Auth\Policy` return the `_meta` of an entry for the usual cases. `create()` takes a full `ZitadelPolicy` for everything else.

```php
use Zitadel\Auth\Policy;
use Zitadel\Auth\Dialect\ZitadelPrincipalKind;
use Zitadel\Auth\Policy\ZitadelPolicy;
use Zitadel\Auth\Policy\ZitadelLoginRule;
use Zitadel\Auth\Policy\ZitadelTeamRule;

/** @return array<string, mixed> */
function strictMeta(): array
{
    return Policy\create(new ZitadelPolicy(
        scopes: ['todos:delete'],
        roles: ['admin'],
        // The argument `teamId` of the call must name the active team.
        team: new ZitadelTeamRule('teamId'),
        login: new ZitadelLoginRule(mfa: true, maxAgeSeconds: 300),
        callers: [ZitadelPrincipalKind::User],
    ));
}

/** @return array<string, mixed> */
function openMeta(): array
{
    // Needs no token.
    return Policy\create(new ZitadelPolicy(public: true));
}
```

Entries without a rule need a token. A caller without a token may initialize and list, and call public entries. Its lists show the public entries and the entries that have no rule and no mapping. Set `anonymousListing: false` to ask for a token from the start. Scopes in `scopes` on the endpoint are needed for each call with a token, and a request for a login names them. `ZitadelPolicy` also sets roles, the active team, the age and strength of the login and the kinds of caller.

- A role rule needs an active team in the token. ZITADEL v4 sends it when the `urn:zitadel:iam:user:resourceowner` scope is requested.

A call without a token that needs one gets 401. A call without a needed scope gets 403 and `insufficient_scope`. A weak or old login gets 401 and `insufficient_user_authentication`.

## Control who sees each tool

A list shows each caller only what that caller may use; To show an entry to every caller who can list, set `visibleToEveryone: true` in its `ZitadelPolicy`, or set it on the endpoint for all entries and `false` on a rule to keep one out. It only changes the list: a call still needs what the rule asks for.

Unless an entry is visible to everyone, a list holds only what the caller can call. The endpoint removes an entry when the kind of caller, the role, the team or the policy refuses it. An entry stays when the user only needs more scope or a stronger login, because the refusal of the call tells the client how to get it. Entries of resource templates, and COAZ mappings that read the arguments of a call, are decided at the call. The policy is asked once for each listed entry.

## Fine-grained authorization

Give the endpoint an AuthZEN address with `authzen`, or your own decider with `decider`, but not both. The address builds a `ZitadelAuthZenDecider` with the default settings. Every call, list and read then asks the decider, and every doubt refuses. A refusal is HTTP 200 with the JSON-RPC error `-32001` and the message `permission_missing`, not 403. If the decider gives no answer, the error is `-32603`. An entry can name its own question in `_meta`; without one, the default mapping of the COAZ binding applies.

```php
use Mcp\Server\Capability\Registry;
use Zitadel\Auth\Identifier\ZitadelResourceUrl;
use Zitadel\Auth\Policy;
use Zitadel\Auth\Policy\ZitadelMcpEndpoint;
use Zitadel\Auth\ZitadelAuth;

function policyEndpoint(ZitadelAuth $auth, Registry $registry): ZitadelMcpEndpoint
{
    return new ZitadelMcpEndpoint(
        $auth,
        $registry,
        new ZitadelResourceUrl('https://mcp.example.com/mcp'),
        authzen: 'https://pdp.example.com',
    );
}

/** @return array<string, mixed> */
function deleteMeta(): array
{
    // The decider asks whether the caller may delete the to-do that the argument `id` names.
    return Policy\coaz('todos.delete', 'todo', Policy\arg('id'));
}
```

Expressions start with `$` and select from `token` and `params`. Give another `ZitadelExpressionEvaluatorInterface` as the `expressions` option for more.

The decider speaks AuthZEN 1.0. There is no separate OpenFGA client: for an OpenFGA server, build the decider with its AuthZEN address and `idEncoding: ZitadelIdEncoding::OpenFga`, and pass it as `decider`, as `examples/mcp` does.

- An ID that is a number must be a whole number up to 2^53-1. A fraction or a larger number is refused, and so is a message with a number that a 64-bit floating point reader would change, so the ID that is checked is the one your tool reads. Send such an ID as a string.
- An entry with a COAZ mapping needs a decider, from `authzen` or `decider`. Without one, the endpoint answers 500.
- A public entry with a COAZ mapping still needs a token.

A policy decides about the arguments of the call, so the tool must use the same arguments. In `examples/mcp`, `delete_todo` looks for the to-do only in the list that the endpoint asked about.

## Sender-bound tokens (DPoP)

A endpoint can ask for a DPoP proof on each request with a token. See [stolen token protection](stolen-token-protection.md).

```php
use Mcp\Server\Capability\Registry;
use Psr\Clock\ClockInterface;
use Zitadel\Auth\Policy;
use Zitadel\Auth\Identifier\ZitadelResourceUrl;
use Zitadel\Auth\Policy\ZitadelPolicy;
use Zitadel\Auth\Policy\ZitadelMcpEndpoint;
use Zitadel\Auth\Policy\ZitadelProof;
use Zitadel\Auth\Proof\ZitadelDPoPChecker;
use Zitadel\Auth\Proof\ZitadelReplayGuard;
use Zitadel\Auth\ZitadelAuth;

function boundEndpoint(ZitadelAuth $auth, Registry $registry, ClockInterface $clock): ZitadelMcpEndpoint
{
    $checker = new ZitadelDPoPChecker(new ZitadelReplayGuard($auth->cache()), $clock, allowBearer: true);

    return new ZitadelMcpEndpoint($auth, $registry, new ZitadelResourceUrl('https://api.example.com/mcp'), proofs: [$checker]);
}

/** @return array<string, mixed> */
function paymentRule(): array
{
    return Policy\create(new ZitadelPolicy(proof: ZitadelProof::DPoP));
}
```

To require a proof for some entries only, allow bearer tokens and give those entries the rule `proof`. To require it for every request, leave out `allowBearer` and set `anonymousListing: false`. The endpoint refuses to start without it. An entry with a DPoP rule needs a checker, else a call gets 500.

## Sessions, origins and browser clients

A server without `setSession` answers without sessions. Give a session store when you need them.

- A session that a token opened stays with that caller. Another caller gets 404.
- At most 1000 sessions that were opened without a token exist at one time. The next one closes the one that was used longest ago, which then gets 404. When all of them are still opening, the next one gets 429. A session stops to count when a caller with a token claims it, when it ends, and after 30 minutes without use. The count is in the `cache` and changes under the `locker` of the library. The default locker covers one host, so give a shared one for several hosts.
- A session that was opened without a token goes on after a login: the first caller with a token claims it. It then never changes its owner, and another caller, also one without a token, gets 404. The endpoint keeps this in the `cache` of the library for a day of no use, so processes and servers must share the cache. With `ZitadelMemoryCache` under PHP-FPM every request after an anonymous `initialize` gets 404, also in a new session: use a shared cache, or set `anonymousListing: false`.
- A request with an `Origin` header gets 403, unless it is the origin of the server or is in `origins`. Set `origins` for a web client on another origin. The endpoint answers the CORS preflight of these origins and adds the CORS headers to its answers. If you also use `CorsMiddleware` or `DnsRebindingProtectionMiddleware` of the SDK, give them the same list.

## Try it

Start the demo servers in `examples/mcp` with `make serve`. The [demo README](../examples/mcp/demo/README.md#try-it) has `curl` commands and the status code that each one returns.

## Production checklist

- Use HTTPS, and give the public address as the resource address.
- Give your host to the endpoint and to the middleware of the SDK. Never turn these checks off.
- List only the origins of your own web clients in `origins`.
- Give every tool, prompt and resource a rule. An entry without a rule needs a token and nothing more.
- Mark an entry public only if every person on the network can call it.
- Set `anonymousListing: false` if the names of your tools are not public.
- Do not set `audiences` wider than your tokens need. The endpoint logs a warning when you accept a shared audience.
- Share the `cache` and the `locker` between all processes and servers.
- Check in each tool that the object belongs to the list or team that the rule checked.
- Keep client secrets in the environment, not in the code.

## Connect to MCP servers

`ZitadelMcpClient` finds the login server of an MCP server (RFC 9728, RFC 8414), logs the user in, and gives a PSR-18 client that adds the token only for that server. When a server asks for more scope or a stronger login, it asks the user again. Every address that a server names must be public, unless it is listed in the `allowedPrivateHosts` option.

```php
use Psr\Http\Client\ClientInterface;
use Psr\Http\Message\ServerRequestInterface;
use Zitadel\Auth\Failure\ZitadelLoginRequiredException;
use Zitadel\Auth\Identifier\ZitadelResourceUrl;
use Zitadel\Auth\Client\ZitadelMcpClient;

function connect(ZitadelMcpClient $client, string $userId): ClientInterface|string
{
    try {
        return $client->connect(new ZitadelResourceUrl('https://mcp.example.com/mcp'), $userId);
    } catch (ZitadelLoginRequiredException $e) {
        // Redirect the user to this address.
        return $e->loginUrl?->toString() ?? '';
    }
}

// At the redirect address. The owner must be the one who started the login.
function finish(ZitadelMcpClient $client, ServerRequestInterface $request, string $userId): ZitadelResourceUrl
{
    return $client->finish($request, $userId);
}
```

`connectService()` gives a client with a token without a user, for a job.

### Scopes that a server asks for

The MCP server names the scopes that the client asks the login server for, in its discovery document and in a challenge. By default the client takes no reserved scope from a server: `urn:zitadel:` scopes give access to Zitadel or to another project, and `team:` and `idp:` scopes choose the team and the login. The argument `serverScopes: [new ZitadelScope('orders:read')]` limits a server to the listed scopes, and a listed reserved scope is then taken too. The argument `scopes` adds scopes of your own.

The client does not check the audience of the token that it receives. A Zitadel token can name the project and other clients of it as audiences, so such a check would refuse normal tokens. Use `allowedIssuers` to limit the login servers.

### The client ID

List the MCP servers for which the client may use the application itself, with its client ID and credential, at the configured issuer:

```php
use Zitadel\Auth\Client\ZitadelMcpClient;
use Zitadel\Auth\ZitadelAuth;

function ownClient(ZitadelAuth $auth): ZitadelMcpClient
{
    return new ZitadelMcpClient($auth, appClientServers: ['https://mcp.example.com']);
}
```

An entry is an origin: the scheme, the host and the port. `http` is only for `localhost`, `127.0.0.1` and `[::1]`, and another entry is refused with `config_invalid`. The list is empty by default, so no server gets the identity of the application. For another server, give a fixed registration, or serve a Client ID Metadata Document: its address is the client ID. Login servers that support it use it.

```php
use Psr\Http\Message\ResponseInterface;
use Psr\Http\Message\ServerRequestInterface;
use Zitadel\Auth\Identifier\ZitadelClientId;
use Zitadel\Auth\Identifier\ZitadelIssuer;
use Zitadel\Auth\Client\ZitadelClientDocument;
use Zitadel\Auth\Client\ZitadelClientDocumentHandler;
use Zitadel\Auth\Client\ZitadelClientInfo;
use Zitadel\Auth\Client\ZitadelFixedRegistration;
use Zitadel\Auth\Client\ZitadelMcpClient;
use Zitadel\Auth\Client\ZitadelTokenStoreInterface;
use Zitadel\Auth\Port\ZitadelHttpClient;
use Zitadel\Auth\ZitadelAuth;

function document(): ZitadelClientDocument
{
    return new ZitadelClientDocument(
        'https://app.example.com/oauth/client.json',
        new ZitadelClientInfo('Example', ['https://app.example.com/auth/callback']),
    );
}

function serveDocument(ZitadelHttpClient $http, ServerRequestInterface $request): ResponseInterface
{
    return new ZitadelClientDocumentHandler(document(), $http)->handle($request);
}

function client(ZitadelAuth $auth, ZitadelTokenStoreInterface $store): ZitadelMcpClient
{
    $fixed = new ZitadelFixedRegistration(new ZitadelIssuer('https://login.partner.example'), new ZitadelClientId('abc'));

    return new ZitadelMcpClient($auth, [$fixed, document()], $store);
}
```

Without a store, tokens stay in memory. Under PHP-FPM they are gone after each request, so `finish()` followed by `connect()` asks for the login again: give a store there. A store is a `ZitadelTokenStoreInterface` with `get`, `put` and an atomic `take`; values are sealed with the `secrets` of the configuration, which belong to web login and need its `redirectUrl` and `lifetime`, so a store of your own needs them: without them the client throws `config_invalid`. `allowedIssuers` limits which login servers are accepted.

## Reference

### What the endpoint refuses

The endpoint refuses: an unknown tool with 403, a missing scope with 403 and `insufficient_scope`, a weak login with 401 and `insufficient_user_authentication`, a missing role or team with 403, a broken rule with 500, a batch or unreadable body with 400, a body over `bodyLimit` with 413 and an unknown host with 421.

- `subscriptions/listen` can name 19 resources at most.
- The endpoint reads a list to its end and answers one page without a cursor. A list of more than 100 pages of your server is refused.
- A resource address is looked up as the server does it. An address with control characters gets 403. A resource template gets 403 for an address that a handler can read as another one, such as with dot segments or needless encoding, and for another spelling of a single resource.
- A method that the endpoint does not know, and that names an entry, gets 403.
- A tool or prompt argument that differs from a declared name only in letter case gets 400.

### Read the caller inside a tool

```php
use Mcp\Server\RequestContext;
use Zitadel\Auth\Policy\ZitadelMcpEndpoint;

function whoami(ZitadelMcpEndpoint $endpoint): \Closure
{
    return static fn(RequestContext $context): string => $endpoint->caller($context)->id->value ?? 'nobody';
}
```

### Ask the user during a tool call

`askUrl` sends the user to a page of your server. The answer counts once, for the same user, tool and arguments. It needs web login configured, so that the page can check the session.

```php
use Mcp\Schema\Result\InputRequiredResult;
use Mcp\Server\RequestContext;
use Psr\Http\Message\ServerRequestInterface;
use Zitadel\Auth\Policy\ZitadelMcpEndpoint;
use Zitadel\Auth\Policy\ZitadelUrlQuestion;

function deleteWithQuestion(ZitadelMcpEndpoint $endpoint): \Closure
{
    return static function (RequestContext $context, string $id) use ($endpoint): InputRequiredResult|string {
        $answer = $endpoint->askUrl($context, new ZitadelUrlQuestion('/confirm', 'Confirm the deletion.'));
        if (!$answer->answered) {
            return $answer->result() ?? 'No answer.';
        }

        return 'Deleted ' . $id;
    };
}

// The page `/confirm`, behind the session middleware and a form with a CSRF check.
function confirmed(ZitadelMcpEndpoint $endpoint, ServerRequestInterface $request): void
{
    $endpoint->urlAnswer($request)->complete();
}
```

### Ask for consent

A call to another API can fail with `consent_required`. The error keeps the link as `consentUrl` and the reason as `consentCause`. `askConsent($context, $error)` offers the link as an MCP URL mode elicitation. The link must be https on the origin of the login server, or on one of the `consentOrigins` of `ZitadelAuthOptions`; the library never fetches it. A client without URL mode gets an error whose message has no link. Retrying the call after the consent works, and a retry that still needs consent asks again. The consent page of the login server must check that the user who consents is the user who made the call.

### Server card, AI catalog and server metadata

```php
use Psr\Http\Message\ResponseInterface;
use Psr\Http\Message\ServerRequestInterface;
use Zitadel\Auth\Policy\ZitadelMcpEndpoint;
use Zitadel\Auth\Policy\ZitadelServerCard;

function documents(ZitadelMcpEndpoint $endpoint, ServerRequestInterface $request): ResponseInterface
{
    $card = new ZitadelServerCard('com.example/todos', '1.0.0', 'A todo list.');

    return match ($request->getUri()->getPath()) {
        '/mcp/server-card' => $endpoint->serverCard($card)->handle($request),
        '/.well-known/ai-catalog.json' => $endpoint->aiCatalog()->handle($request),
        // For older clients that look for the login server here.
        '/.well-known/oauth-authorization-server' => $endpoint->serverMetadata()->handle($request),
        default => $endpoint->metadata()->handle($request),
    };
}
```
