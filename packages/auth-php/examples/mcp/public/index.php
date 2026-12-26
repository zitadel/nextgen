<?php

declare(strict_types=1);

use GuzzleHttp\Client;
use Laminas\HttpHandlerRunner\Emitter\SapiEmitter;
use Mcp\Schema\Tool;
use Mcp\Server\Capability\Registry;
use Mcp\Server\RequestContext;
use Mcp\Server\Server;
use Mcp\Server\Session\FileSessionStore;
use Mcp\Server\Transport\Http\Middleware\CorsMiddleware;
use Mcp\Server\Transport\Http\Middleware\DnsRebindingProtectionMiddleware;
use Mcp\Server\Transport\StreamableHttpTransport;
use Nyholm\Psr7\Factory\Psr17Factory;
use Nyholm\Psr7Server\ServerRequestCreator;
use Zitadel\Auth\Config\ZitadelAuthConfig;
use Zitadel\Auth\Dialect\ZitadelPrincipalKind;
use Zitadel\Auth\Identifier\ZitadelAudience;
use Zitadel\Auth\Identifier\ZitadelResourceUrl;
use Zitadel\Auth\Mcp\ZitadelAccess;
use Zitadel\Auth\Mcp\ZitadelMcpGate;
use Zitadel\Auth\Mcp\ZitadelServerCard;
use Zitadel\Auth\Port\ZitadelHttp;
use Zitadel\Auth\Port\ZitadelMemoryCache;
use Zitadel\Auth\ZitadelAuth;

require __DIR__ . '/../vendor/autoload.php';

$env = getenv();
$factory = new Psr17Factory();
$client = new Client(['timeout' => 10, 'connect_timeout' => 5, 'allow_redirects' => false]);

$auth = new ZitadelAuth(
    ZitadelAuthConfig::fromEnv($env),
    ZitadelHttp::from($client, $factory),
    new ZitadelMemoryCache(),
);

$address = new ZitadelResourceUrl($env['ZITADEL_RESOURCE_URL'] ?? '');
$registry = new Registry();
$gate = new ZitadelMcpGate(
    $auth,
    $registry,
    $address,
    // ZITADEL v4 puts the project ID into `aud`, not the address of the server.
    audiences: [new ZitadelAudience($env['ZITADEL_PROJECT_ID'] ?? '')],
    // A token that does not show a login of a person counts as a service.
    callers: [ZitadelPrincipalKind::User, ZitadelPrincipalKind::Service],
);

$noArguments = ['type' => 'object', 'properties' => new \stdClass(), 'required' => []];

$registry->registerTool(
    new Tool('whoami', title: null, inputSchema: $noArguments, description: 'Says who calls.', annotations: null),
    static fn(RequestContext $context): string => $gate->caller($context)->id->value ?? 'nobody',
);
$registry->registerTool(
    new Tool(
        'list_todos',
        title: null,
        inputSchema: $noArguments,
        description: 'Lists the todos.',
        annotations: null,
        meta: ZitadelAccess::meta(scopes: ['todos:read']),
    ),
    static fn(): string => 'Write the docs.',
);
$registry->registerTool(
    new Tool(
        'delete_todo',
        title: null,
        inputSchema: ['type' => 'object', 'properties' => ['id' => ['type' => 'string']], 'required' => ['id']],
        description: 'Deletes one todo.',
        annotations: null,
        meta: ZitadelAccess::meta(scopes: ['todos:delete']),
    ),
    static fn(string $id): string => 'Deleted ' . $id . '.',
);

$server = Server::builder()
    ->setServerInfo('todos', '1.0.0')
    ->setRegistry($registry)
    ->setSession(new FileSessionStore(sys_get_temp_dir() . '/zitadel-example-mcp'))
    ->build();

$request = new ServerRequestCreator($factory, $factory, $factory, $factory)->fromGlobals();
// `nyholm/psr7-server` adds a second `Host` header, and the gate accepts exactly one.
$request = $request->withHeader('Host', $request->getHeader('Host')[0] ?? '');
$path = $request->getUri()->getPath();
$endpoint = (string) parse_url($address->value, PHP_URL_PATH);
$host = (string) parse_url($address->value, PHP_URL_HOST);

$response = match ($path) {
    '/.well-known/oauth-protected-resource' . $endpoint => $gate->metadata()->handle($request),
    '/.well-known/ai-catalog.json' => $gate->aiCatalog()->handle($request),
    $endpoint . '/server-card' => $gate->serverCard(
        new ZitadelServerCard('com.example/todos', '1.0.0', 'A todo list.'),
    )->handle($request),
    $endpoint => $server->run(new StreamableHttpTransport(
        $request,
        $factory,
        $factory,
        // The gate runs after the CORS and DNS rebinding protection of the SDK.
        middleware: [
            new CorsMiddleware(),
            new DnsRebindingProtectionMiddleware([$host], responseFactory: $factory, streamFactory: $factory),
            $gate,
        ],
    )),
    default => $factory->createResponse(404),
};

new SapiEmitter()->emit($response);
