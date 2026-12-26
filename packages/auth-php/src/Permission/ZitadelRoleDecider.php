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
            if (!$q->subject instanceof ZitadelRole) {
                return new ZitadelAnswer(false, 'not a role question');
            }
            $held = $q->principal->hasRole($q->subject, $q->team);

            return new ZitadelAnswer($held, $held ? 'role held' : 'role missing');
        }, $questions);
    }
}
