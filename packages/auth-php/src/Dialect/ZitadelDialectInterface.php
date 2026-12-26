<?php

declare(strict_types=1);

namespace Zitadel\Auth\Dialect;

use Zitadel\Auth\Identifier\ZitadelIdpId;
use Zitadel\Auth\Identifier\ZitadelProjectId;
use Zitadel\Auth\Identifier\ZitadelScope;
use Zitadel\Auth\Identifier\ZitadelTeamId;
use Zitadel\Auth\Jose\ZitadelClaims;

/**
 * The difference between ZITADEL versions: scope names and claim names.
 */
interface ZitadelDialectInterface
{
    /**
     * The scopes that the inputs need. Without inputs, the base scopes of the version.
     *
     * @param list<ZitadelProjectId> $projects
     * @return list<ZitadelScope>
     */
    public function scopes(?ZitadelTeamId $team, ?ZitadelIdpId $idpHint, array $projects): array;

    /**
     * @throws \Zitadel\Auth\Failure\ZitadelTokenInvalidException when there is no subject
     */
    public function principal(ZitadelClaims $claims): ZitadelPrincipal;
}
