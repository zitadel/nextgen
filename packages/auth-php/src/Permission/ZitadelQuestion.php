<?php

declare(strict_types=1);

namespace Zitadel\Auth\Permission;

use Zitadel\Auth\Dialect\ZitadelPrincipal;
use Zitadel\Auth\Identifier\ZitadelRole;
use Zitadel\Auth\Identifier\ZitadelScope;
use Zitadel\Auth\Identifier\ZitadelTeamId;

/**
 * May this user do this? The subject is a role, a scope or an action.
 */
final readonly class ZitadelQuestion
{
    /**
     * @param ZitadelTeamId|null $team the team in which the role must be held
     * @param array<string, mixed> $context
     */
    public function __construct(
        public ZitadelPrincipal $principal,
        public ZitadelRole|ZitadelScope|ZitadelAction $subject,
        public ?ZitadelObjectRef $object = null,
        public ?ZitadelTeamId $team = null,
        public array $context = [],
    ) {}
}
