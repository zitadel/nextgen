<?php

declare(strict_types=1);

namespace Zitadel\Auth\Session;

use Psr\Http\Message\ResponseInterface;
use Psr\Http\Message\ServerRequestInterface;

/**
 * One `Set-Cookie` value. It is always `HttpOnly`, `SameSite=Lax` and `Path=/`.
 */
final readonly class ZitadelCookie
{
    /** @param int|null $maxAge seconds; zero or less deletes the cookie, null keeps it for the browser session */
    public function __construct(
        public string $name,
        #[\SensitiveParameter]
        public string $value,
        public ?int $maxAge,
        public bool $secure = true,
    ) {}

    public function toHeader(): string
    {
        return sprintf(
            '%s=%s; Path=/%s; HttpOnly; SameSite=Lax%s',
            $this->name,
            $this->value,
            $this->maxAge === null ? '' : '; Max-Age=' . max(0, $this->maxAge),
            $this->secure ? '; Secure' : '',
        );
    }

    /**
     * A response that writes a cookie of a session is kept by no cache.
     *
     * @param list<self> $cookies
     */
    #[\NoDiscard]
    public static function apply(array $cookies, ResponseInterface $response): ResponseInterface
    {
        foreach ($cookies as $cookie) {
            $response = $response->withAddedHeader('Set-Cookie', $cookie->toHeader());
        }

        return $cookies === [] ? $response : $response->withHeader('Cache-Control', 'private, no-store');
    }

    /**
     * The cookies that the response does not set yet. A cookie that the handler set wins, such as
     * the one that a logout deletes.
     *
     * @internal
     * @param list<self> $cookies
     * @return list<self>
     */
    public static function unset(array $cookies, ResponseInterface $response): array
    {
        $set = array_map(static fn(string $line): string => explode('=', $line, 2)[0], $response->getHeader('Set-Cookie'));

        return array_values(array_filter($cookies, static fn(self $c): bool => !in_array($c->name, $set, true)));
    }

    /** The value of a cookie of the request, or null. */
    public static function read(ServerRequestInterface $request, string $name): ?string
    {
        $value = $request->getCookieParams()[$name] ?? null;

        return is_string($value) && $value !== '' ? $value : null;
    }
}
