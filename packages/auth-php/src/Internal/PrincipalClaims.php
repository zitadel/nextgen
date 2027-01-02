<?php

declare(strict_types=1);

namespace Zitadel\Auth\Internal;

use Zitadel\Auth\Dialect\ZitadelPrincipal;
use Zitadel\Auth\Dialect\ZitadelPrincipalKind;
use Zitadel\Auth\Failure\ZitadelTokenInvalidException;
use Zitadel\Auth\Identifier\ZitadelClientId;
use Zitadel\Auth\Identifier\ZitadelScope;
use Zitadel\Auth\Identifier\ZitadelTeamId;
use Zitadel\Auth\Identifier\ZitadelUserId;
use Zitadel\Auth\Jose\ZitadelClaims;

/**
 * The claims that both ZITADEL versions share.
 *
 * @internal
 */
final class PrincipalClaims
{
    /**
     * @param array<array-key, list<string>> $roles
     * @param bool $ownAudience a client in its own audience marks a person (ZITADEL v4 and Nextgen)
     * @param bool $delegation a delegation marks a person (Nextgen only)
     */
    public static function principal(
        ZitadelClaims $claims,
        ?ZitadelTeamId $team,
        array $roles,
        bool $ownAudience = false,
        bool $delegation = false,
    ): ZitadelPrincipal {
        $subject = $claims->string('sub') ?? throw new ZitadelTokenInvalidException('The token has no subject.');
        $scopes = $claims->strings('scope');
        if (count($scopes) === 1) {
            $scopes = explode(' ', $scopes[0]);
        }
        $names = [];
        foreach ($scopes as $scope) {
            if ($scope !== '') {
                $names[] = new ZitadelScope($scope);
            }
        }
        $clientId = $claims->string('client_id');
        $acr = $claims->string('acr');
        $amr = $claims->strings('amr');
        $authTime = $claims->time('auth_time');
        $actor = $claims->map('act')['sub'] ?? null;
        // A machine token names the account of the machine as client_id. A signed token of a person
        // there has no claim of the login, but its audience holds the application in client_id, or
        // it has a delegation; a machine is never in its own audience and never has a delegation
        // that makes it a person.
        $machine = $clientId !== null && ($clientId === $subject
            || ($clientId === $claims->string('username') && $claims->string('sid') === null));
        $own = $ownAudience && $clientId !== null && in_array($clientId, $claims->strings('aud'), true);
        $delegated = $delegation && $claims->string('delegation_id') !== null;
        $person = $authTime !== null || $acr !== null || $amr !== [] || $claims->string('sid') !== null || $own || $delegated;

        return new ZitadelPrincipal(
            kind: $person && !$machine ? ZitadelPrincipalKind::User : ZitadelPrincipalKind::Service,
            id: new ZitadelUserId($subject),
            claims: $claims,
            team: $team,
            roles: $roles,
            scopes: $names,
            clientId: $clientId === null ? null : new ZitadelClientId($clientId),
            acr: $acr,
            amr: $amr,
            authTime: $authTime,
            actor: is_string($actor) && $actor !== '' ? new ZitadelUserId($actor) : null,
        );
    }
}
