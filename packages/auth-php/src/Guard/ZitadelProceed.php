<?php

declare(strict_types=1);

namespace Zitadel\Auth\Guard;

use Zitadel\Auth\Dialect\ZitadelPrincipal;
use Zitadel\Auth\Session\ZitadelCookie;
use Zitadel\Auth\Session\ZitadelUserSession;

/**
 * The request goes on.
 */
final readonly class ZitadelProceed
{
    /**
     * @param list<ZitadelCookie> $cookies cookies to set on the response
     * @param array<string, string|list<string>> $headers headers to add to the response
     */
    public function __construct(
        public ?ZitadelPrincipal $principal = null,
        public ?ZitadelUserSession $session = null,
        public array $cookies = [],
        public array $headers = [],
    ) {}
}
