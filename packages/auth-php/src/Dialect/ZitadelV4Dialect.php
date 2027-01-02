<?php

declare(strict_types=1);

namespace Zitadel\Auth\Dialect;

use Zitadel\Auth\Identifier\ZitadelIdpId;
use Zitadel\Auth\Identifier\ZitadelScope;
use Zitadel\Auth\Identifier\ZitadelTeamId;
use Zitadel\Auth\Internal\PrincipalClaims;
use Zitadel\Auth\Jose\ZitadelClaims;

/**
 * ZITADEL v4, the opt-in dialect for the ZITADEL that runs today: `urn:zitadel:` scopes and claims.
 */
final readonly class ZitadelV4Dialect implements ZitadelDialectInterface
{
    private const string ROLES = 'urn:zitadel:iam:org:project:roles';
    private const string OWNER = 'urn:zitadel:iam:user:resourceowner:id';

    #[\Override]
    public function scopes(?ZitadelTeamId $team, ?ZitadelIdpId $idpHint, array $projects): array
    {
        $names = ['urn:zitadel:iam:user:resourceowner', 'urn:zitadel:iam:org:projects:roles'];
        if ($team !== null) {
            $names[] = 'urn:zitadel:iam:org:id:' . $team->value;
        }
        if ($idpHint !== null) {
            $names[] = 'urn:zitadel:iam:org:idp:id:' . $idpHint->value;
        }
        foreach ($projects as $project) {
            $names[] = 'urn:zitadel:iam:org:project:id:' . $project->value . ':aud';
        }

        return array_map(static fn(string $name): ZitadelScope => new ZitadelScope($name), $names);
    }

    #[\Override]
    public function principal(ZitadelClaims $claims): ZitadelPrincipal
    {
        $roles = [];
        foreach ($claims->map(self::ROLES) ?? [] as $role => $teams) {
            $roles[$role] = is_array($teams) ? array_map(strval(...), array_keys($teams)) : [];
        }
        $owner = $claims->string(self::OWNER);

        return PrincipalClaims::principal($claims, $owner === null ? null : new ZitadelTeamId($owner), $roles, ownAudience: true);
    }
}
