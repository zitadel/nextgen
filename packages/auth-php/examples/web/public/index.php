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
use Psr\Http\Message\ResponseInterface;
use Psr\Http\Message\ServerRequestInterface;
use Psr\Http\Server\RequestHandlerInterface;
use Zitadel\Auth\Config\ZitadelAuthConfig;
use Zitadel\Auth\Dialect\ZitadelPrincipal;
use Zitadel\Auth\Guard\ZitadelGuardInterface;
use Zitadel\Auth\Identifier\ZitadelAudience;
use Zitadel\Auth\Identifier\ZitadelResourceUrl;
use Zitadel\Auth\Identifier\ZitadelRole;
use Zitadel\Auth\Identifier\ZitadelScope;
use Zitadel\Auth\Policy\ZitadelMcpEndpoint;
use Zitadel\Auth\Port\ZitadelHttpClient;
use Zitadel\Auth\Port\ZitadelPdoCache;
use Zitadel\Auth\ZitadelAuth;

require __DIR__ . '/../vendor/autoload.php';

$env = getenv();
$origin = ($env['APP_ORIGIN'] ?? '') !== '' ? $env['APP_ORIGIN'] : 'http://localhost:3000';
$audience = new ZitadelAudience($env['ZITADEL_CLIENT_ID'] ?? '');
$factory = new Psr17Factory();
$client = new Client(['timeout' => 10, 'connect_timeout' => 5, 'allow_redirects' => false]);

$database = new \PDO('sqlite:' . sys_get_temp_dir() . '/zitadel-example-web.sqlite', options: [\PDO::ATTR_TIMEOUT => 5]);
$database->exec('CREATE TABLE IF NOT EXISTS zitadel_cache (cache_key VARCHAR(255) PRIMARY KEY, value TEXT NOT NULL, expires_at BIGINT NOT NULL, owner VARCHAR(255))');
$database->exec('CREATE INDEX IF NOT EXISTS zitadel_cache_owner ON zitadel_cache (owner, expires_at)');
$database->exec('CREATE INDEX IF NOT EXISTS zitadel_cache_expires_at ON zitadel_cache (expires_at)');

$auth = new ZitadelAuth(
    ZitadelAuthConfig::fromEnv($env),
    ZitadelHttpClient::from($client, $factory),
    new ZitadelPdoCache($database),
);

$apiUrl = new ZitadelResourceUrl($origin . '/api');
$todos = $auth->resource($apiUrl, audiences: [$audience], scopes: [new ZitadelScope('todos:read')]);
$admin = $auth->resource($apiUrl, audiences: [$audience], roles: [new ZitadelRole('admin')]);

$registry = new Registry();
$mcp = new ZitadelMcpEndpoint($auth, $registry, new ZitadelResourceUrl($origin . '/mcp'), audiences: [$audience]);
$schema = ['type' => 'object', 'properties' => new stdClass(), 'required' => []];
$registry->registerTool(
    new Tool('whoami', title: null, inputSchema: $schema, description: 'Says who you are.', annotations: null),
    static fn(RequestContext $context): string => $mcp->caller($context)?->id->value ?? '',
);
$registry->registerTool(
    new Tool(
        'list_todos',
        title: null,
        inputSchema: $schema,
        description: 'Lists the to-dos.',
        annotations: null,
        meta: \Zitadel\Auth\Policy\scopes('todos:read'),
    ),
    static fn(): string => "Write the report\nReview the pull request",
);
$server = Server::builder()
    ->setServerInfo('todo-demo', '1')
    ->setRegistry($registry)
    ->setSession(new FileSessionStore(sys_get_temp_dir() . '/zitadel-example-web-mcp'))
    ->build();
$host = (string) new \Uri\Rfc3986\Uri($origin)->getRawHost();

$handler = static fn(\Closure $handle): RequestHandlerInterface => new readonly class ($handle) implements RequestHandlerInterface {
    /** @param \Closure(ServerRequestInterface): ResponseInterface $handle */
    public function __construct(private \Closure $handle) {}

    public function handle(ServerRequestInterface $request): ResponseInterface
    {
        return ($this->handle)($request);
    }
};

$respond = static fn(int $status, string $type, string $body): ResponseInterface => $factory->createResponse($status)
    ->withHeader('Content-Type', $type)
    ->withBody($factory->createStream($body));

$document = static fn(string $title, string $body): string => sprintf(
    "<!doctype html>\n<meta charset=\"utf-8\">\n<title>%1\$s</title>\n<h1>%1\$s</h1>\n%2\$s\n",
    htmlspecialchars($title),
    $body,
);

$refused = static function (ServerRequestInterface $request, ResponseInterface $response) use ($document, $factory): ResponseInterface {
    $status = $response->getStatusCode();
    $message = match ($status) {
        401 => 'Send a valid bearer token to use this route.',
        403 => 'Your token does not have the scope or role that this route needs.',
        default => 'The server could not check your access. Try again later.',
    };
    if (str_starts_with($request->getUri()->getPath(), '/api/')) {
        return $response->withHeader('Content-Type', 'application/json')
            ->withBody($factory->createStream(json_encode(['status' => $status, 'message' => $message], JSON_THROW_ON_ERROR)));
    }
    $title = match ($status) {
        400 => 'Bad Request',
        401 => 'Unauthorized',
        403 => 'Forbidden',
        500 => 'Internal Server Error',
        503 => 'Service Unavailable',
        default => 'Error',
    };

    return $response->withHeader('Content-Type', 'text/html; charset=utf-8')
        ->withBody($factory->createStream($document($title, '<p>' . htmlspecialchars($message) . "</p>\n<p><a href=\"/\">Back to the start</a></p>")));
};

$protect = static function (ZitadelGuardInterface $guard, \Closure $handle) use ($auth, $handler, $refused): \Closure {
    return static function (ServerRequestInterface $request) use ($auth, $guard, $handle, $handler, $refused): ResponseInterface {
        $proceeded = false;
        $response = $auth->guards->middleware($guard)->process($request, $handler(
            static function (ServerRequestInterface $request) use ($handle, &$proceeded): ResponseInterface {
                $proceeded = true;
                /** @var ResponseInterface $response */
                $response = $handle($request);

                return $response;
            },
        ));

        return $proceeded || $response->getStatusCode() < 400 ? $response : $refused($request, $response);
    };
};

$callerOf = static function (ServerRequestInterface $request): string {
    $principal = $request->getAttribute(ZitadelPrincipal::class);

    return $principal instanceof ZitadelPrincipal ? $principal->id->value : '';
};

$home = static function (ServerRequestInterface $request) use ($callerOf, $respond, $document): ResponseInterface {
    return $respond(200, 'text/html; charset=utf-8', $document(
        'Signed in',
        '<p>Hello ' . htmlspecialchars($callerOf($request)) . ".</p>\n"
        . '<form method="post" action="/auth/logout"><button type="submit">Sign out</button></form>',
    ));
};

$listTodos = static function (ServerRequestInterface $request) use ($callerOf, $respond): ResponseInterface {
    return $respond(200, 'application/json', json_encode([
        'caller' => $callerOf($request),
        'todos' => ['Write the report', 'Review the pull request'],
    ], JSON_THROW_ON_ERROR | JSON_UNESCAPED_SLASHES) . "\n");
};

$adminOnly = static function (ServerRequestInterface $request) use ($callerOf, $respond): ResponseInterface {
    return $respond(200, 'application/json', json_encode([
        'caller' => $callerOf($request),
        'role' => 'admin',
    ], JSON_THROW_ON_ERROR | JSON_UNESCAPED_SLASHES) . "\n");
};

$reportsPage = static function (ServerRequestInterface $request) use ($callerOf, $respond, $document): ResponseInterface {
    return $respond(200, 'text/html; charset=utf-8', $document(
        'Reports',
        '<p>Reports for ' . htmlspecialchars($callerOf($request)) . '.</p>',
    ));
};

$request = new ServerRequestCreator($factory, $factory, $factory, $factory)->fromGlobals();
$path = $request->getUri()->getPath();

$response = match (true) {
    str_starts_with($path, '/auth/') => $auth->routes()->handle($request),
    $path === '/' => $protect($auth->guards->login(), $home)($request),
    $path === '/api/todos' => $protect($todos, $listTodos)($request),
    $path === '/api/admin' => $protect($admin, $adminOnly)($request),
    $path === '/reports' => $protect($auth->guards->role(new ZitadelRole('admin')), $reportsPage)($request),
    $path === '/.well-known/oauth-protected-resource/api' => $todos->document()->toResponse($factory, $factory),
    $path === '/mcp' => $server->run(new StreamableHttpTransport(
        $request,
        $factory,
        $factory,
        middleware: [
            new CorsMiddleware(),
            new DnsRebindingProtectionMiddleware([$host], responseFactory: $factory, streamFactory: $factory),
            $mcp,
        ],
    )),
    $path === '/.well-known/oauth-protected-resource/mcp' => $mcp->metadata()->handle($request),
    $path === '/.well-known/oauth-authorization-server' => $mcp->serverMetadata()->handle($request),
    default => $factory->createResponse(404),
};

new SapiEmitter()->emit($response);
