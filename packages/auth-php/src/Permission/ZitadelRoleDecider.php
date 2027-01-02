<?php

declare(strict_types=1);

namespace Zitadel\Auth\Permission;

use Zitadel\Auth\Identifier\ZitadelRole;

/**
 * Answers role questions only, so a scope named `admin` never passes a role check.
 */
final readonly class ZitadelRoleDecider implements ZitadelDeciderInterface
{
    #[\Override]
    public function decide(array $questions): array
    {
        return array_map(static function (ZitadelQuestion $q): ZitadelAnswer {
            if (!$q->subject instanceof ZitadelRole || $q->object !== null) {
                return new ZitadelAnswer(false, 'not a role question');
            }
            // A role belongs to a team. Without an active team, no role counts.
            $team = $q->team ?? $q->principal->team;
            $held = $team !== null && $q->principal->hasRole($q->subject, $team);

            return new ZitadelAnswer($held, $held ? 'role held' : 'role missing');
        }, $questions);
    }
}
