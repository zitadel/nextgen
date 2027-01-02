<?php

declare(strict_types=1);

namespace Zitadel\Auth\Proxy;

use Psr\Http\Message\RequestInterface;
use Psr\Http\Message\ResponseInterface;

/**
 * Decides which headers and cookies pass the hosted proxy.
 */
final readonly class ZitadelProxyHeaders
{
    private const string SERVER_COOKIE = 'zitadel_session';
    private const array DROPPED = [
        'proxy-authorization', 'accept-encoding', 'cookie', 'forwarded', 'host',
        'connection', 'keep-alive', 'transfer-encoding', 'upgrade', 'te',
    ];

    /**
     * @param string $appCookie the session cookie of the application
     * @param \Uri\Rfc3986\Uri $app the public address of the application
     * @param string $path the reserved path
     * @param string $loginPath the login page of the application
     * @param string $peer the address that the request came from
     * @param bool $trusted keeps the X-Forwarded-For of the request
     * @param string|null $sharedCookie the value of the cookie of the server that goes up, only with
     *                                  the session probe of a browser without a cookie of the application
     */
    public function __construct(
        private string $appCookie,
        private \Uri\Rfc3986\Uri $app,
        private string $path,
        private string $loginPath = '',
        private string $peer = '',
        private bool $trusted = false,
        #[\SensitiveParameter]
        private ?string $sharedCookie = null,
    ) {}

    /**
     * Puts the headers of the browser request on the request to ZITADEL, without what must not pass,
     * and says how the request reached the application. The Authorization of the caller passes.
     */
    public function request(RequestInterface $from, RequestInterface $to): RequestInterface
    {
        // A header that the Connection header names belongs to this connection only.
        $named = array_map(trim(...), explode(',', strtolower($from->getHeaderLine('Connection'))));
        foreach ($from->getHeaders() as $name => $values) {
            $lower = strtolower((string) $name);
            if (
                in_array($lower, self::DROPPED, true) || in_array($lower, $named, true) || str_starts_with($lower, 'x-forwarded-')
                || (str_starts_with($lower, 'x-zitadel-') && $lower !== 'x-zitadel-csrf')
            ) {
                continue;
            }
            $to = $to->withHeader((string) $name, $values);
        }
        $cookies = [];
        $own = $this->sharedCookie;
        foreach (explode(';', $from->getHeaderLine('Cookie')) as $pair) {
            [$name, $value] = [...explode('=', trim($pair), 2), null];
            if ($name === null || $value === null) {
                continue;
            }
            if ($name === $this->appCookie) {
                $own = $value;
                // Only the cookies of ZITADEL go up: those of the application stay with it.
            } elseif (str_starts_with($this->bare($name), '_z')) {
                $cookies[] = $name . '=' . $value;
            }
        }
        if ($own !== null && $own !== '') {
            $cookies[] = '__Host-' . self::SERVER_COOKIE . '=' . $own;
        }
        if ($cookies !== []) {
            $to = $to->withHeader('Cookie', implode('; ', $cookies));
        }
        $port = $this->app->getPort();
        $to = $to
            ->withHeader('X-Forwarded-Prefix', $this->path)
            ->withHeader('X-Forwarded-Host', $this->app->getRawHost() . ($port === null ? '' : ':' . $port))
            ->withHeader('X-Forwarded-Proto', $this->app->getScheme() ?? 'https');
        if ($this->loginPath !== '') {
            // The server accepts a path only, without a query.
            $to = $to->withHeader('X-Zitadel-Login-Path', substr($this->loginPath, 0, strcspn($this->loginPath, '?#')));
        }
        if ($this->peer !== '') {
            $before = $this->trusted ? $from->getHeaderLine('X-Forwarded-For') : '';
            $to = $to->withHeader('X-Forwarded-For', $before === '' ? $this->peer : $before . ', ' . $this->peer);
        }

        return $to;
    }

    /**
     * Removes encodings, moves redirects onto the application and renames the session cookie of
     * the server to the one of the application. An answer that writes a session cookie is kept
     * by no cache.
     */
    public function response(ResponseInterface $response, string $requestPath): ResponseInterface
    {
        $cookies = $response->getHeader('Set-Cookie');
        $location = $response->getHeaderLine('Location');
        $response = $response->withoutHeader('Set-Cookie')->withoutHeader('Content-Encoding')
            ->withoutHeader('Transfer-Encoding')->withoutHeader('Location');
        $writesSession = false;
        foreach ($cookies as $cookie) {
            $parts = array_map(trim(...), explode(';', $cookie));
            [$name, $value] = [...explode('=', $parts[0], 2), ''];
            if ($this->bare($name) === self::SERVER_COOKIE) {
                $kept = array_filter(
                    array_slice($parts, 1),
                    static fn(string $p): bool => preg_match('/^(path|domain|httponly|samesite|secure)(=|$)/i', $p) !== 1,
                );
                $secure = str_starts_with($this->appCookie, '__Host-') ? ['Secure'] : [];
                $cookie = implode('; ', [$this->appCookie . '=' . $value, 'Path=/', ...$kept, 'HttpOnly', 'SameSite=Lax', ...$secure]);
            } elseif ($this->isSessionCookie($name)) {
                continue;
            }
            $writesSession = $writesSession || $this->isSessionCookie($name);
            $response = $response->withAddedHeader('Set-Cookie', $cookie);
        }
        if ($writesSession) {
            $response = $response->withHeader('Cache-Control', 'private, no-store');
        }
        $moved = $this->location($location, $requestPath);

        return $moved === null ? $response : $response->withHeader('Location', $moved);
    }

    /** Only the path, the query and the fragment of a redirect survive. */
    private function location(string $value, string $requestPath): ?string
    {
        if ($value === '' || preg_match('/[\\\\\r\n]/', $value) === 1) {
            return null;
        }
        $target = \Uri\Rfc3986\Uri::parse($value, new \Uri\Rfc3986\Uri('https://app.invalid' . $requestPath));
        if ($target === null || !in_array($target->getScheme(), ['https', 'http'], true)) {
            return null;
        }
        $query = $target->getRawQuery();
        $fragment = $target->getRawFragment();

        return '/' . ltrim($target->getRawPath(), '/') . ($query === null ? '' : '?' . $query)
            . ($fragment === null ? '' : '#' . $fragment);
    }

    private function bare(string $name): string
    {
        return str_starts_with($name, '__Host-') ? substr($name, 7) : $name;
    }

    /** A session cookie of the server or of any application. */
    private function isSessionCookie(string $name): bool
    {
        $bare = $this->bare($name);

        return $bare === self::SERVER_COOKIE || str_starts_with($bare, self::SERVER_COOKIE . '_');
    }
}
