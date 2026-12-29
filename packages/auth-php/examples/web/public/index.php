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
use Zitadel\Auth\Identifier\ZitadelRole;
use Zitadel\Auth\Port\ZitadelHttpClient;
use Zitadel\Auth\Port\ZitadelPdoCache;
use Zitadel\Auth\Session\ZitadelUserSession;
use Zitadel\Auth\ZitadelAuth;

require __DIR__ . '/../vendor/autoload.php';

$factory = new Psr17Factory();
$client = new Client(['timeout' => 10, 'connect_timeout' => 5, 'allow_redirects' => false]);

// PHP forgets its memory after each request, so the cache must live outside the process.
$database = new \PDO('sqlite:' . sys_get_temp_dir() . '/zitadel-example-web.sqlite', options: [\PDO::ATTR_TIMEOUT => 5]);
$database->exec('CREATE TABLE IF NOT EXISTS zitadel_cache (cache_key VARCHAR(255) PRIMARY KEY, value TEXT NOT NULL, expires_at BIGINT NOT NULL, owner VARCHAR(255))');
$database->exec('CREATE INDEX IF NOT EXISTS zitadel_cache_owner ON zitadel_cache (owner, expires_at)');
$database->exec('CREATE INDEX IF NOT EXISTS zitadel_cache_expires_at ON zitadel_cache (expires_at)');

$auth = new ZitadelAuth(
    ZitadelAuthConfig::fromEnv(getenv()),
    ZitadelHttpClient::from($client, $factory),
    new ZitadelPdoCache($database),
);

$page = static fn(string $body): ResponseInterface => $factory->createResponse(200)
    ->withHeader('Content-Type', 'text/html; charset=utf-8')
    ->withHeader('Cache-Control', 'no-store')
    ->withBody($factory->createStream('<!doctype html><title>Example</title>' . $body));

$handler = static fn(\Closure $handle): RequestHandlerInterface => new readonly class ($handle) implements RequestHandlerInterface {
    /** @param \Closure(ServerRequestInterface): ResponseInterface $handle */
    public function __construct(private \Closure $handle) {}

    public function handle(ServerRequestInterface $request): ResponseInterface
    {
        return ($this->handle)($request);
    }
};

$home = $handler(static function (ServerRequestInterface $request) use ($page): ResponseInterface {
    $session = $request->getAttribute(ZitadelUserSession::class);

    return $page($session instanceof ZitadelUserSession
        ? '<p>You are logged in. <a href="/profile">Profile</a></p>'
        : '<p><a href="/auth/login?return_to=/profile">Log in</a></p>');
});

$profile = $handler(static function (ServerRequestInterface $request) use ($page): ResponseInterface {
    $principal = $request->getAttribute(ZitadelPrincipal::class);
    $id = $principal instanceof ZitadelPrincipal ? $principal->id->value : '';

    // Logout changes state, so it is a form and not a link.
    return $page(
        '<p>User ' . htmlspecialchars($id) . '</p>'
        . '<p><a href="/admin">Admin</a></p>'
        . '<form method="post" action="/auth/logout"><button>Log out</button></form>',
    );
});

$admin = $handler(static fn(ServerRequestInterface $request): ResponseInterface => $page('<p>You are an admin.</p>'));

$request = new ServerRequestCreator($factory, $factory, $factory, $factory)->fromGlobals();
$path = $request->getUri()->getPath();

$response = match (true) {
    str_starts_with($path, '/auth/') => $auth->routes()->handle($request),
    $path === '/' => $auth->sessionMiddleware()->process($request, $home),
    $path === '/profile' => $auth->guards->middleware($auth->guards->login())->process($request, $profile),
    $path === '/admin' => $auth->guards->middleware($auth->guards->all(
        $auth->guards->login(),
        $auth->guards->role(new ZitadelRole('admin')),
    ))->process($request, $admin),
    default => $factory->createResponse(404),
};

new SapiEmitter()->emit($response);
