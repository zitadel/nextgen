<?php

declare(strict_types=1);

namespace Zitadel\Auth\Guard;

use Psr\Http\Message\ServerRequestInterface;
use Zitadel\Auth\Dialect\ZitadelPrincipal;
use Zitadel\Auth\Failure\ZitadelErrorCode;
use Zitadel\Auth\Identifier\ZitadelUserId;

/**
 * Refuses a support employee who acts as a customer (the `act` claim).
 */
final readonly class ZitadelActorGuard implements ZitadelGuardInterface
{
    /**
     * @param (\Closure(ZitadelUserId): bool)|null $allowed which other person may act
     */
    public function __construct(private ?\Closure $allowed = null) {}

    #[\Override]
    public function decide(ServerRequestInterface $request): ZitadelProceed|ZitadelRefuse
    {
        $principal = $request->getAttribute(ZitadelPrincipal::class);
        if (!$principal instanceof ZitadelPrincipal) {
            return new ZitadelRefuse(401, ZitadelErrorCode::LoginRequired);
        }

        return $principal->actor === null || ($this->allowed !== null && ($this->allowed)($principal->actor) === true)
            ? new ZitadelProceed()
            : new ZitadelRefuse(403, ZitadelErrorCode::PermissionMissing);
    }
}
