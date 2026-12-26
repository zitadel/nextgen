<?php

declare(strict_types=1);

namespace Zitadel\Auth\Dialect;

use Zitadel\Auth\Identifier\ZitadelIdpId;
use Zitadel\Auth\Identifier\ZitadelScope;
use Zitadel\Auth\Identifier\ZitadelTeamId;
use Zitadel\Auth\Internal\PrincipalClaims;
use Zitadel\Auth\Jose\ZitadelClaims;

/**
 * ZITADEL nextgen: `team:` and `idp:` scopes, `team_id` and `roles` claims.
 */
final readonly class ZitadelV5Dialect implements ZitadelDialectInterface
{
    #[\Override]
    public function scopes(?ZitadelTeamId $team, ?ZitadelIdpId $idpHint, array $projects): array
    {
        $scopes = [];
        if ($team !== null) {
            $scopes[] = new ZitadelScope('team:' . $team->value);
        }
        if ($idpHint !== null) {
            $scopes[] = new ZitadelScope('idp:' . $idpHint->value);
        }

        return $scopes;
    }

    #[\Override]
    public function principal(ZitadelClaims $claims): ZitadelPrincipal
    {
        $team = $claims->string('team_id');
        $roles = [];
        foreach ($claims->strings('roles') as $role) {
            $roles[$role] = $team === null ? [] : [$team];
        }

        return PrincipalClaims::principal($claims, $team === null ? null : new ZitadelTeamId($team), $roles);
    }
}
