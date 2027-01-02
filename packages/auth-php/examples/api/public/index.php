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
use Zitadel\Auth\Identifier\ZitadelAudience;
use Zitadel\Auth\Identifier\ZitadelResourceUrl;
use Zitadel\Auth\Identifier\ZitadelRole;
use Zitadel\Auth\Port\ZitadelHttpClient;
use Zitadel\Auth\Port\ZitadelMemoryCache;
use Zitadel\Auth\ZitadelAuth;

require __DIR__ . '/../vendor/autoload.php';

$env = getenv();
$factory = new Psr17Factory();
$client = new Client(['timeout' => 10, 'connect_timeout' => 5, 'allow_redirects' => false]);
$auth = new ZitadelAuth(
    ZitadelAuthConfig::fromEnv($env),
    ZitadelHttpClient::from($client, $factory),
    new ZitadelMemoryCache(),
);

$audiences = ($env['API_AUDIENCE'] ?? '') === '' ? [] : [new ZitadelAudience($env['API_AUDIENCE'])];
$api = $auth->resource(
    new ZitadelResourceUrl('http://localhost:3001'),
    audiences: $audiences,
    roles: [new ZitadelRole('admin')],
);

$orders = new readonly class ($factory) implements RequestHandlerInterface {
    public function __construct(private Psr17Factory $factory) {}

    public function handle(ServerRequestInterface $request): ResponseInterface
    {
        $principal = $request->getAttribute(ZitadelPrincipal::class);
        $caller = $principal instanceof ZitadelPrincipal ? $principal->id->value : '';

        return $this->factory->createResponse(200)
            ->withHeader('Content-Type', 'text/plain; charset=utf-8')
            ->withBody($this->factory->createStream('Orders of ' . $caller . "\n"));
    }
};

$request = new ServerRequestCreator($factory, $factory, $factory, $factory)->fromGlobals();

$response = match ($request->getUri()->getPath()) {
    '/.well-known/oauth-protected-resource' => $api->document()->toResponse($factory, $factory),
    '/orders' => $auth->guards->middleware($api)->process($request, $orders),
    default => $factory->createResponse(404),
};

new SapiEmitter()->emit($response);
