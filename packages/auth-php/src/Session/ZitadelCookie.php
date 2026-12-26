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
    /** @param int $maxAge seconds; zero or less deletes the cookie */
    public function __construct(
        public string $name,
        #[\SensitiveParameter]
        public string $value,
        public int $maxAge,
        public bool $secure = true,
    ) {}

    public function toHeader(): string
    {
        return sprintf(
            '%s=%s; Path=/; Max-Age=%d; HttpOnly%s; SameSite=Lax',
            $this->name,
            $this->value,
            max(0, $this->maxAge),
            $this->secure ? '; Secure' : '',
        );
    }

    /** @param list<self> $cookies */
    #[\NoDiscard]
    public static function apply(array $cookies, ResponseInterface $response): ResponseInterface
    {
        foreach ($cookies as $cookie) {
            $response = $response->withAddedHeader('Set-Cookie', $cookie->toHeader());
        }

        return $response;
    }

    /** The value of a cookie of the request, or null. */
    public static function read(ServerRequestInterface $request, string $name): ?string
    {
        $value = $request->getCookieParams()[$name] ?? null;

        return is_string($value) && $value !== '' ? $value : null;
    }
}
