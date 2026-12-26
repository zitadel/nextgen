<?php

declare(strict_types=1);

namespace Zitadel\Auth\Login;

use Zitadel\Auth\Session\ZitadelCookie;
use Zitadel\Auth\Session\ZitadelUserSession;

/**
 * The new session, the cookies to set or clear, and the checked return address.
 */
final readonly class ZitadelLoginResult
{
    /** @param list<ZitadelCookie> $cookies */
    public function __construct(
        public ZitadelUserSession $session,
        public array $cookies,
        public \Uri\Rfc3986\Uri $returnTo,
    ) {}
}
