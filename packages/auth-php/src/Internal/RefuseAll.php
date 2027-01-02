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
    public function __construct(
        private int $status = 403,
        private ZitadelErrorCode $code = ZitadelErrorCode::PermissionMissing,
    ) {}

    #[\Override]
    public function decide(ServerRequestInterface $request): ZitadelRefuse
    {
        return new ZitadelRefuse($this->status, $this->code);
    }
}
