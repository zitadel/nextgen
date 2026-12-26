<?php

declare(strict_types=1);

namespace Zitadel\Auth\Guard;

use Psr\Http\Message\ServerRequestInterface;
use Zitadel\Auth\Login\ZitadelRedirect;

/**
 * Decides about one request.
 *
 * @phpstan-type ZitadelGuardResult ZitadelProceed|ZitadelRedirect|ZitadelRefuse
 *
 * @phpstan-type ZitadelGuardResult ZitadelProceed|ZitadelRedirect|ZitadelRefuse
 */
interface ZitadelGuardInterface
{
    public function decide(ServerRequestInterface $request): ZitadelProceed|ZitadelRedirect|ZitadelRefuse;
}
