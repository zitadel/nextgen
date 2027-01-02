<?php

declare(strict_types=1);

use GuzzleHttp\Client;
use Laminas\HttpHandlerRunner\Emitter\SapiEmitter;
use Nyholm\Psr7\Factory\Psr17Factory;
use Nyholm\Psr7Server\ServerRequestCreator;
use Psr\Http\Message\ResponseInterface;
use Psr\Http\Message\ServerRequestInterface;
use Psr\Http\Server\RequestHandlerInterface;
use Zitadel\Auth\Config\ZitadelAuthConfig;
use Zitadel\Auth\Dialect\ZitadelPrincipal;
use Zitadel\Auth\Dialect\ZitadelPrincipalKind;
use Zitadel\Auth\Dialect\ZitadelV4Dialect;
use Zitadel\Auth\Guard\ZitadelAllGuards;
use Zitadel\Auth\Guard\ZitadelPermissionGuard;
use Zitadel\Auth\Identifier\ZitadelAudience;
use Zitadel\Auth\Identifier\ZitadelResourceUrl;
use Zitadel\Auth\Identifier\ZitadelRole;
use Zitadel\Auth\Identifier\ZitadelScope;
use Zitadel\Auth\Permission\ZitadelRoleDecider;
use Zitadel\Auth\Port\ZitadelHttpClient;
use Zitadel\Auth\Port\ZitadelMemoryCache;
use Zitadel\Auth\ZitadelAuth;
use Zitadel\Auth\ZitadelAuthOptions;

require __DIR__ . '/../vendor/autoload.php';

$env = getenv();
$factory = new Psr17Factory();
$client = new Client(['timeout' => 10, 'connect_timeout' => 5, 'allow_redirects' => false]);

// The memory cache lives for one request under PHP-FPM and `php -S`. That only costs a reload of
// the keys here. A web application needs a shared cache, see the web example.
$auth = new ZitadelAuth(
    ZitadelAuthConfig::fromEnv($env),
    ZitadelHttpClient::from($client, $factory),
    new ZitadelMemoryCache(),
    new ZitadelAuthOptions(dialect: new ZitadelV4Dialect()),
);

$api = $auth->resource(
    new ZitadelResourceUrl($env['ZITADEL_RESOURCE_URL'] ?? ''),
    // ZITADEL v4 puts the project ID into `aud`, not the address of the API.
    audiences: [new ZitadelAudience($env['ZITADEL_PROJECT_ID'] ?? '')],
    scopes: [new ZitadelScope('orders:read')],
    callers: [ZitadelPrincipalKind::User, ZitadelPrincipalKind::Service],
    problemDetails: true,
);

$orders = new readonly class ($factory) implements RequestHandlerInterface {
    public function __construct(private Psr17Factory $factory) {}

    public function handle(ServerRequestInterface $request): ResponseInterface
    {
        $principal = $request->getAttribute(ZitadelPrincipal::class);
        $body = json_encode(
            ['caller' => $principal instanceof ZitadelPrincipal ? $principal->id->value : null, 'orders' => []],
            JSON_THROW_ON_ERROR,
        );

        return $this->factory->createResponse(200)
            ->withHeader('Content-Type', 'application/json')
            ->withBody($this->factory->createStream($body));
    }
};

$request = new ServerRequestCreator($factory, $factory, $factory, $factory)->fromGlobals();
$path = $request->getUri()->getPath();

$response = match ($path) {
    parse_url($api->metadataUrl, PHP_URL_PATH) => $api->document()->toResponse($factory, $factory),
    '/orders' => $auth->guards->middleware($api)->process($request, $orders),
    // The same token check, and then the caller must hold the role `admin`.
    '/admin/orders' => $auth->guards->middleware(
        new ZitadelAllGuards($api, new ZitadelPermissionGuard(new ZitadelRoleDecider(), new ZitadelRole('admin'))),
    )->process($request, $orders),
    default => $factory->createResponse(404),
};

new SapiEmitter()->emit($response);
