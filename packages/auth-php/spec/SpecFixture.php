<?php

declare(strict_types=1);

namespace Zitadel\Auth\Spec;

use GuzzleHttp\Client;
use Nyholm\Psr7\Factory\Psr17Factory;
use Nyholm\Psr7\ServerRequest;
use Psr\Http\Message\ResponseInterface;
use Psr\Http\Message\ServerRequestInterface;
use Psr\Http\Server\RequestHandlerInterface;
use Zitadel\Auth\Config\ZitadelAuthConfig;
use Zitadel\Auth\Config\ZitadelLifetime;
use Zitadel\Auth\Credential\ZitadelSealer;
use Zitadel\Auth\Credential\ZitadelSecret;
use Zitadel\Auth\Dialect\ZitadelPrincipal;
use Zitadel\Auth\Dialect\ZitadelV4Dialect;
use Zitadel\Auth\Guard\ZitadelGuardInterface;
use Zitadel\Auth\Identifier\ZitadelClientId;
use Zitadel\Auth\Identifier\ZitadelResourceUrl;
use Zitadel\Auth\Login\ZitadelLoginStartOptions;
use Zitadel\Auth\Port\ZitadelHttpClient;
use Zitadel\Auth\Port\ZitadelMemoryCache;
use Zitadel\Auth\Session\ZitadelMemoryStore;
use Zitadel\Auth\Session\ZitadelStoredSession;
use Zitadel\Auth\Session\ZitadelUserSession;
use Zitadel\Auth\Testkit\ZitadelFixedClock;
use Zitadel\Auth\Testkit\ZitadelScriptedTransport;
use Zitadel\Auth\ZitadelAuth;
use Zitadel\Auth\ZitadelAuthOptions;

/**
 * An application that logs in at the mock server, and a browser that visits it.
 */
final class SpecFixture
{
    public const string APP = 'https://app.example.com';
    public const string API = 'https://orders.example.com';
    public const string CLIENT_SECRET = 'test-client-secret';
    public const string SEAL_SECRET = '0123456789abcdef0123456789abcdef';

    /** @var list<self> */
    private static array $running = [];

    /** @var list<string> the errors that the running spec saw */
    private static array $errors = [];

    /** @var array<string, string> */
    public array $cookies = [];

    /** @var array<string, ZitadelGuardInterface> */
    private array $routes = [];

    /** @var list<string> */
    private array $bodies = [];

    private function __construct(
        public readonly ZitadelAuth $auth,
        public readonly string $server,
        public readonly ZitadelFixedClock $clock,
        public readonly ZitadelHttpClient $http,
        public readonly ZitadelScriptedTransport $transport,
        public readonly SpecRouter $router,
        public readonly SpecLogger $logger,
        public readonly ZitadelMemoryCache $cache,
    ) {}

    /**
     * @param string $issuer the name of an issuer of the mock server
     * @param (\Closure(SpecParts): array<string, mixed>)|null $options named arguments of `ZitadelAuthOptions`
     */
    public static function start(
        string $issuer = 'zitadel',
        ?\Closure $options = null,
        ?string $clientSecret = self::CLIENT_SECRET,
        string $clientId = 'test-client',
        bool $web = true,
    ): self {
        $server = MockServer::url();
        $clock = new ZitadelFixedClock(time());
        $router = new SpecRouter();
        $transport = new ZitadelScriptedTransport($router);
        $factory = new Psr17Factory();
        $http = ZitadelHttpClient::from($transport, $factory);
        $logger = new SpecLogger();
        $cache = new ZitadelMemoryCache(clock: $clock);
        $lifetime = new ZitadelLifetime(new \DateInterval('PT1H'), new \DateInterval('PT2H'));
        $sealer = new ZitadelSealer([new ZitadelSecret(self::SEAL_SECRET)]);
        $config = new ZitadelAuthConfig(
            $server . '/' . $issuer,
            new ZitadelClientId($clientId),
            $clientSecret === null ? null : new ZitadelSecret($clientSecret),
            $web ? self::APP . '/auth/callback' : null,
            $web ? [new ZitadelSecret(self::SEAL_SECRET)] : [],
            $web ? $lifetime : null,
        );
        $named = $options === null ? [] : $options(new SpecParts($server, $clock, $http, $cache, $sealer, $lifetime));
        $arguments = ['clock' => $clock, 'logger' => $logger, 'dialect' => new ZitadelV4Dialect(), ...$named];
        $auth = new ZitadelAuth($config, $http, $cache, self::options($arguments));
        $fixture = new self($auth, $server, $clock, $http, $transport, $router, $logger, $cache);
        if ($web) {
            $fixture->protect('/orders', $auth->guards->login());
        }
        self::$running[] = $fixture;

        return $fixture;
    }

    /** An application that keeps its sessions in a store. */
    public static function stored(string $issuer = 'zitadel', ?ZitadelMemoryStore $store = null): self
    {
        $store ??= new ZitadelMemoryStore();

        return self::start($issuer, static fn(SpecParts $p): array => [
            'sessionSource' => new ZitadelStoredSession($store, $p->sealer, $p->lifetime, $p->clock),
        ]);
    }

    /**
     * Keeps the text of an error, so that the leak check reads it too.
     *
     * @param \Closure(): mixed $call
     * @return \Closure(): mixed
     */
    public static function watch(\Closure $call): \Closure
    {
        return static function () use ($call): mixed {
            try {
                return $call();
            } catch (\Throwable $error) {
                self::$errors[] = (string) $error;
                throw $error;
            }
        };
    }

    /** No token or secret may reach a log, an error or the body of an answer. */
    public static function assertNoLeaks(): void
    {
        $running = self::$running;
        $texts = self::$errors;
        self::$running = [];
        self::$errors = [];
        $secrets = [
            self::CLIENT_SECRET, self::SEAL_SECRET, 'project-secret', 'webhook-signing-key',
            substr(MockServer::clientKey(), 40, 40),
        ];
        foreach ($running as $fixture) {
            array_push($texts, ...$fixture->logger->lines, ...$fixture->bodies);
            array_push($secrets, ...$fixture->router->issued);
        }
        $text = implode("\n", $texts);
        foreach ($secrets as $secret) {
            \PHPUnit\Framework\Assert::assertStringNotContainsString($secret, $text, 'A secret leaked.');
        }
    }

    public function protect(string $path, ZitadelGuardInterface $guard): void
    {
        $this->routes[$path] = $guard;
    }

    /**
     * @param array<string, string> $headers
     * @param array<string, string> $form
     */
    public function request(
        string $method,
        string $address,
        array $headers = [],
        array $form = [],
        ?string $body = null,
    ): ServerRequestInterface {
        $address = str_starts_with($address, '/') ? self::APP . $address : $address;
        if ($form !== []) {
            $body = http_build_query($form);
            $headers += ['Content-Type' => 'application/x-www-form-urlencoded'];
        }
        if ($this->cookies !== []) {
            $headers += ['Cookie' => implode('; ', array_map(
                static fn(string $name, string $value): string => $name . '=' . $value,
                array_keys($this->cookies),
                $this->cookies,
            ))];
        }
        $request = new ServerRequest($method, $address, $headers, $body);
        parse_str($request->getUri()->getQuery(), $query);

        return $request->withQueryParams($query)->withCookieParams($this->cookies)->withParsedBody($form === [] ? null : $form);
    }

    /**
     * @param array<string, string> $headers
     * @param array<string, string> $form
     */
    public function send(
        string $method,
        string $address,
        array $headers = [],
        array $form = [],
        ?string $body = null,
    ): ResponseInterface {
        $request = $this->request($method, $address, $headers, $form, $body);
        $path = $request->getUri()->getPath();
        if (str_starts_with($path, '/auth/') || str_starts_with($path, '/__nextgen/')) {
            $response = $this->auth->routes()->handle($request);
        } else {
            $guard = $this->routes[$path] ?? null;
            $response = $guard === null
                ? $this->http->responseFactory->createResponse(404)
                : $this->auth->guards->middleware($guard)->process($request, $this->handler());
        }
        $this->keep($response);
        $this->bodies[] = (string) $response->getBody();

        return $response;
    }

    public function get(string $address): ResponseInterface
    {
        return $this->send('GET', $address, ['Accept' => 'text/html']);
    }

    /** Follows the redirects of the application and of the mock server, like a browser. */
    public function visit(string $address): ResponseInterface
    {
        $response = $this->get($address);
        for ($hops = 0; $hops < 10 && in_array($response->getStatusCode(), [302, 303], true); $hops++) {
            $location = $response->getHeaderLine('Location');
            if (str_starts_with($location, $this->server)) {
                $location = self::follow($location);
            }
            $response = $this->get($location);
        }

        return $response;
    }

    /** Logs in with a login that asks for the APIs. */
    public function logInFor(ZitadelResourceUrl ...$resources): void
    {
        $start = $this->auth->login->start(new ZitadelLoginStartOptions(resources: array_values($resources)));
        $this->keep($start->toResponse($this->http->responseFactory));
        $this->get(self::follow($start->location->toString()));
    }

    /** The address that the mock server sends the browser to. */
    public static function follow(string $address): string
    {
        return new Client(['allow_redirects' => false, 'timeout' => 30])->get($address)->getHeaderLine('Location');
    }

    /** Starts a login and returns the address of the callback, before the application sees it. */
    public function callback(string $start = '/auth/login'): string
    {
        return self::follow($this->get($start)->getHeaderLine('Location'));
    }

    /** The session that the cookies of the browser hold. */
    public function session(): ZitadelUserSession
    {
        return $this->auth->sessions->load($this->request('GET', '/'))
            ?? throw new \RuntimeException('The browser has no session.');
    }

    /** The number of calls to one endpoint of the login server. */
    public function calls(string $endpoint): int
    {
        return count(array_filter(
            $this->transport->requests,
            static fn(\Psr\Http\Message\RequestInterface $r): bool => str_ends_with($r->getUri()->getPath(), $endpoint),
        ));
    }

    /**
     * The form of the last call to one endpoint.
     *
     * @return array<array-key, mixed>
     */
    public function lastForm(string $endpoint): array
    {
        foreach (array_reverse($this->transport->requests) as $request) {
            if (str_ends_with($request->getUri()->getPath(), $endpoint)) {
                parse_str((string) $request->getBody(), $form);

                return $form;
            }
        }
        throw new \RuntimeException('No call was sent to ' . $endpoint);
    }

    /**
     * A token straight from the mock server, as a client of its own.
     *
     * @param array<string, string> $form
     * @return array<array-key, mixed>
     */
    public function grant(array $form = [], ?string $issuer = null): array
    {
        $base = $issuer === null ? $this->auth->config->issuer->value : $this->server . '/' . $issuer;
        $answer = new Client(['timeout' => 30, 'http_errors' => false])->post($base . '/token', ['form_params' => [
            'grant_type' => 'client_credentials',
            'client_id' => 'test-client',
            'client_secret' => self::CLIENT_SECRET,
            ...$form,
        ]]);
        $body = json_decode((string) $answer->getBody(), true, 8, JSON_THROW_ON_ERROR);

        $body = is_array($body) ? $body : [];
        foreach (['access_token', 'refresh_token', 'id_token'] as $name) {
            if (is_string($body[$name] ?? null)) {
                $this->router->issued[] = $body[$name];
            }
        }

        return $body;
    }

    /**
     * An access token straight from the mock server.
     *
     * @param array<string, string> $form
     */
    public function token(array $form = [], ?string $issuer = null): string
    {
        $token = $this->grant($form, $issuer)['access_token'] ?? null;

        return is_string($token) ? $token : throw new \RuntimeException('The mock server gave no token.');
    }

    /** @param array<string, mixed> $arguments */
    private static function options(array $arguments): ZitadelAuthOptions
    {
        return new \ReflectionClass(ZitadelAuthOptions::class)->newInstanceArgs($arguments);
    }

    /** Answers who the caller is. */
    private function handler(): RequestHandlerInterface
    {
        return new readonly class ($this->http) implements RequestHandlerInterface {
            public function __construct(private ZitadelHttpClient $http) {}

            #[\Override]
            public function handle(ServerRequestInterface $request): ResponseInterface
            {
                $principal = $request->getAttribute(ZitadelPrincipal::class);

                return $this->http->responseFactory->createResponse(200)->withBody($this->http->streamFactory->createStream(
                    $principal instanceof ZitadelPrincipal ? $principal->id->value : 'guest',
                ));
            }
        };
    }

    private function keep(ResponseInterface $response): void
    {
        foreach ($response->getHeader('Set-Cookie') as $line) {
            [$name, $value] = [...explode('=', explode(';', $line)[0], 2), ''];
            if ($value === '' || str_contains($line, 'Max-Age=0')) {
                unset($this->cookies[$name]);
            } else {
                $this->cookies[$name] = $value;
            }
        }
    }
}
