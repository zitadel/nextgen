<?php

declare(strict_types=1);

namespace Zitadel\Auth\Internal;

use Psr\Http\Message\ServerRequestInterface;
use Zitadel\Auth\Failure\ZitadelErrorCode;
use Zitadel\Auth\Guard\ZitadelGuardInterface;
use Zitadel\Auth\Guard\ZitadelRefuse;

/**
 * The safe answer when nothing can check a request.
 *
 * @internal
 */
final readonly class RefuseAll implements ZitadelGuardInterface
{
    #[\Override]
    public function decide(ServerRequestInterface $request): ZitadelRefuse
    {
        return new ZitadelRefuse(403, ZitadelErrorCode::PermissionMissing);
    }
}
