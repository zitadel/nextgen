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
use Zitadel\Auth\Port\ZitadelHttpClient;
use Zitadel\Auth\Port\ZitadelMemoryCache;
use Zitadel\Auth\Session\ZitadelUserSession;
use Zitadel\Auth\ZitadelAuth;

require __DIR__ . '/../vendor/autoload.php';

$factory = new Psr17Factory();
$config = ZitadelAuthConfig::fromEnv(getenv());
$client = new Client(['timeout' => $config->proxyTimeout->s, 'allow_redirects' => false, 'http_errors' => false]);
$auth = new ZitadelAuth($config, ZitadelHttpClient::from($client, $factory), new ZitadelMemoryCache());

$handler = static fn(\Closure $handle): RequestHandlerInterface => new readonly class ($handle) implements RequestHandlerInterface {
    /** @param \Closure(ServerRequestInterface): ResponseInterface $handle */
    public function __construct(private \Closure $handle) {}

    public function handle(ServerRequestInterface $request): ResponseInterface
    {
        return ($this->handle)($request);
    }
};

// The login page loads the web component, which talks to Zitadel through the proxy of the library.
$login = $handler(static fn(): ResponseInterface => $factory->createResponse(200)
    ->withHeader('Content-Type', 'text/html; charset=utf-8')
    ->withBody($factory->createStream(sprintf(
        '<!doctype html><meta charset="utf-8"><title>Sign in</title>'
        . '<script type="module" src="https://cdn.jsdelivr.net/npm/@zitadel/components"></script>'
        . '<zitadel-login variant="page" proxy-path="/__nextgen" project-id="%s"></zitadel-login>',
        htmlspecialchars($config->projectId->value ?? ''),
    ))));

$home = $handler(static function (ServerRequestInterface $request) use ($factory): ResponseInterface {
    $session = $request->getAttribute(ZitadelUserSession::class);
    $name = $session instanceof ZitadelUserSession ? $session->display ?? $session->identifier ?? $session->userId->value : '';

    return $factory->createResponse(200)
        ->withHeader('Content-Type', 'text/plain; charset=utf-8')
        ->withBody($factory->createStream('Hello ' . $name . "\n"));
});

$request = new ServerRequestCreator($factory, $factory, $factory, $factory)->fromGlobals();
$path = $request->getUri()->getPath();

$response = match (true) {
    str_starts_with($path, '/__nextgen/'), str_starts_with($path, '/.well-known/'), $path === '/auth/logout' => $auth->routes()->handle($request),
    $path === '/login' => $auth->guards->middleware($auth->guards->signedOut())->process($request, $login),
    $path === '/' => $auth->guards->middleware($auth->guards->login())->process($request, $home),
    default => $factory->createResponse(404),
};

new SapiEmitter()->emit($response);
