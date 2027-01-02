<?php

declare(strict_types=1);

namespace Zitadel\Auth\Laravel\Spec;

use GuzzleHttp\Client;
use GuzzleHttp\Psr7\ServerRequest;
use Illuminate\Contracts\Auth\Authenticatable;
use Illuminate\Contracts\Config\Repository;
use Illuminate\Contracts\Http\Kernel;
use Illuminate\Foundation\Application;
use Illuminate\Http\Request;
use Illuminate\Routing\Router;
use Illuminate\Support\Facades\Auth;
use Orchestra\Testbench\Foundation\Application as Testbench;
use Symfony\Component\HttpFoundation\Cookie;
use Symfony\Component\HttpFoundation\Response;
use Zitadel\Auth\Authorize\ZitadelAssurance;
use Zitadel\Auth\Dialect\ZitadelV4Dialect;
use Zitadel\Auth\Laravel\Http\Middleware\ZitadelRequire;
use Zitadel\Auth\Laravel\ZitadelServiceProvider;
use Zitadel\Auth\ZitadelAuth;
use Zitadel\Auth\ZitadelAuthOptions;

/**
 * A Laravel application that logs in at the mock server, and a browser that visits it. Requests
 * of the application go through the HTTP kernel, and those of the server over the network.
 */
final class SpecFixture
{
    public const string APP = 'http://localhost';
    public const string API = 'https://orders.example.com';

    /** @var array<string, string> */
    public array $cookies = [];

    private function __construct(public readonly Application $app, public readonly string $server) {}

    /**
     * @param string $issuer the name of an issuer of the mock server
     * @param (\Closure(Application): void)|null $bindings replaces parts before the first request
     */
    public static function start(string $issuer = 'zitadel', ?\Closure $bindings = null): self
    {
        $server = getenv('ZITADEL_SPEC_SERVER');
        if (!is_string($server) || $server === '') {
            throw new \RuntimeException('The mock server has not started.');
        }
        $app = Testbench::create(options: ['extra' => ['providers' => [ZitadelServiceProvider::class]]]);
        // The application registers its error handlers, which would stay after the test.
        restore_error_handler();
        restore_exception_handler();
        $config = $app->make(Repository::class);
        $config->set('app.key', 'base64:' . base64_encode(str_repeat('k', 32)));
        $config->set('session.driver', 'array');
        $config->set('cache.default', 'array');
        $config->set('zitadel', [
            'issuer' => $server . '/' . $issuer,
            'client_id' => 'test-client',
            'client_secret' => 'test-client-secret',
            'redirect_url' => self::APP . '/auth/callback',
            'secret' => '0123456789abcdef0123456789abcdef',
            'session_idle' => 3600,
            'session_max' => 7200,
        ]);
        $app->instance(ZitadelAuthOptions::class, new ZitadelAuthOptions(dialect: new ZitadelV4Dialect()));
        if ($bindings !== null) {
            $bindings($app);
        }
        $fixture = new self($app, $server);
        $fixture->routes($app->make(Router::class));

        return $fixture;
    }

    public function get(string $address): Response
    {
        return $this->send('GET', $address, ['HTTP_ACCEPT' => 'text/html']);
    }

    /**
     * @param array<string, string> $server headers and server values
     * @param array<string, string> $form
     */
    public function send(string $method, string $address, array $server = [], array $form = [], ?string $content = null): Response
    {
        $address = str_starts_with($address, '/') ? self::APP . $address : $address;
        $request = Request::create($address, $method, $form, $this->cookies, server: $server, content: $content);
        $kernel = $this->app->make(Kernel::class);
        $response = $kernel->handle($request);
        $kernel->terminate($request, $response);
        foreach ($response->headers->getCookies() as $cookie) {
            $this->keep($cookie);
        }

        return $response;
    }

    /** Logs in, and gives the access token of the login to a client without cookies. */
    public function accessToken(): string
    {
        $this->visit('/orders');
        $session = $this->app->make(ZitadelAuth::class)->sessions->load(
            new ServerRequest('GET', '/')->withCookieParams($this->cookies),
        );
        $this->cookies = [];

        return $session?->accessToken()->reveal() ?? throw new \RuntimeException('The login gave no session.');
    }

    /** Submits the logout form of the application, with its CSRF token. */
    public function logout(): Response
    {
        $token = (string) $this->get('/csrf')->getContent();

        return $this->send('POST', '/auth/logout', form: ['_token' => $token]);
    }

    /** Follows the redirects of the application and of the mock server, like a browser. */
    public function visit(string $address): Response
    {
        $response = $this->get($address);
        for ($hops = 0; $hops < 10 && $response->isRedirection(); $hops++) {
            $location = (string) $response->headers->get('Location');
            if (str_starts_with($location, $this->server)) {
                $location = self::atServer($location);
            }
            $response = $this->get($location);
        }

        return $response;
    }

    /** The address that the mock server sends the browser to. */
    public static function atServer(string $address): string
    {
        $answer = new Client(['allow_redirects' => false, 'timeout' => 30])->get($address);

        return $answer->getHeaderLine('Location');
    }

    private function keep(Cookie $cookie): void
    {
        $value = (string) $cookie->getValue();
        if ($value === '' || $cookie->isCleared()) {
            unset($this->cookies[$cookie->getName()]);

            return;
        }
        $this->cookies[$cookie->getName()] = $value;
    }

    /** The routes of the application under test. */
    private function routes(Router $router): void
    {
        $who = static function (Request $request): Response {
            $user = $request->user();

            return new Response($user instanceof Authenticatable ? (string) json_encode($user->getAuthIdentifier()) : 'guest');
        };
        $router->middleware('web')->group(static function () use ($router, $who): void {
            $router->get('/open', static fn(): Response => new Response(Auth::guard('zitadel')->check() ? 'user' : 'guest'));
            $router->get('/csrf', static fn(): Response => new Response(csrf_token()));
            $router->get('/orders', $who)->middleware(ZitadelRequire::login());
            $router->get('/account', $who)->middleware('auth:zitadel');
            $router->get('/admin', $who)->middleware(ZitadelRequire::role('admin', team: 'acme'));
            $router->get('/owner', $who)->middleware(ZitadelRequire::role('owner'));
            $router->get('/mfa', $who)->middleware([
                ZitadelRequire::login(),
                ZitadelRequire::stepUp(new ZitadelAssurance(mfa: true)),
            ]);
        });
        // Outside the web group, so no CSRF token is needed.
        $router->post('/submit', $who)->middleware([
            ZitadelRequire::login(),
            ZitadelRequire::stepUp(new ZitadelAssurance(mfa: true)),
        ]);
        $router->get('/api/orders', $who)->middleware(ZitadelRequire::guard('orders-api'));
    }
}
