<?php

declare(strict_types=1);

namespace Zitadel\Auth\Session;

use Psr\Http\Message\ServerRequestInterface;

/**
 * Where sessions live. It never writes to a response: it returns the cookies to set.
 */
interface ZitadelUserSessionSourceInterface
{
    public function load(ServerRequestInterface $request): ?ZitadelUserSession;

    /** @return list<ZitadelCookie> */
    #[\NoDiscard]
    public function save(ZitadelUserSession $session): array;

    /** @return list<ZitadelCookie> */
    #[\NoDiscard]
    public function end(ZitadelUserSession $session): array;
}
