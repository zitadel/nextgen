<?php

declare(strict_types=1);

namespace Zitadel\Auth\Login;

use Psr\Http\Message\ResponseFactoryInterface;
use Psr\Http\Message\ResponseInterface;
use Zitadel\Auth\Session\ZitadelCookie;

/**
 * Sends the browser to a location, which can be relative, and sets the cookies.
 */
final readonly class ZitadelRedirect
{
    /** @param list<ZitadelCookie> $cookies */
    public function __construct(
        public \Uri\Rfc3986\Uri $location,
        public array $cookies = [],
    ) {}

    #[\NoDiscard]
    public function toResponse(ResponseFactoryInterface $responses): ResponseInterface
    {
        return ZitadelCookie::apply($this->cookies, $responses->createResponse(302)
            ->withHeader('Location', $this->location->toString())
            ->withHeader('Cache-Control', 'no-store'));
    }
}
