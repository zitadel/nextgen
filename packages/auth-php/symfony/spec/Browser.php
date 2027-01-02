<?php

declare(strict_types=1);

namespace Zitadel\Auth\Symfony\Spec;

use Nyholm\Psr7\ServerRequest;
use Symfony\Component\HttpClient\HttpClient;
use Symfony\Component\HttpFoundation\Cookie;
use Symfony\Component\HttpFoundation\Request;
use Symfony\Component\HttpFoundation\Response;
use Zitadel\Auth\Symfony\Tests\Kernel;
use Zitadel\Auth\ZitadelAuth;

/**
 * A browser that visits the application. Requests of the application go through the kernel, and
 * those of the server over the network.
 */
final class Browser
{
    public const string APP = 'http://localhost';

    /** @var array<string, string> */
    public array $cookies = [];

    private function __construct(public readonly Kernel $app, public readonly string $server) {}

    /**
     * @param array<string, mixed> $zitadel replaces values of the configuration
     * @param array<string, string> $services
     * @param string $issuer the name of an issuer of the mock server
     */
    public static function start(array $zitadel = [], array $services = [], bool $stateless = true, string $issuer = 'zitadel'): self
    {
        $server = getenv('ZITADEL_SPEC_SERVER');
        if (!is_string($server) || $server === '') {
            throw new \RuntimeException('The mock server has not started.');
        }
        $app = new Kernel($zitadel, $services, $stateless, $server . '/' . $issuer);
        $app->boot();
        // The kernel registers its error handler, which would stay after the test.
        restore_exception_handler();

        return new self($app, $server);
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
        // Every request is a new one for the application, so its services start over.
        $this->app->boot();
        $response = $this->app->handle($request);
        $this->app->terminate($request, $response);
        foreach ($response->headers->getCookies() as $cookie) {
            $this->keep($cookie);
        }

        return $response;
    }

    /** Submits the logout form of the application, with its CSRF token. */
    public function logout(): Response
    {
        $token = (string) $this->get('/csrf')->getContent();

        return $this->send('POST', '/auth/logout', ['HTTP_ORIGIN' => self::APP], ['_csrf_token' => $token]);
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
        $headers = HttpClient::create(['max_redirects' => 0, 'timeout' => 30])->request('GET', $address)->getHeaders(false);

        return $headers['location'][0] ?? '';
    }

    public function holds(string $cookie): bool
    {
        return ($this->cookies[$cookie] ?? '') !== '';
    }

    /** The access token of a login of the browser, which then forgets its cookies. */
    public function accessToken(): string
    {
        $this->visit('/who');
        $auth = $this->app->getContainer()->get(ZitadelAuth::class);
        if (!$auth instanceof ZitadelAuth) {
            throw new \RuntimeException('The application has no Zitadel service.');
        }
        $token = $auth->sessions->load(new ServerRequest('GET', '/')->withCookieParams($this->cookies))?->accessToken()->reveal()
            ?? throw new \RuntimeException('There is no login.');
        $this->cookies = [];

        return $token;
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
}
