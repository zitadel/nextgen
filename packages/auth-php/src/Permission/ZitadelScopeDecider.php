<?php

declare(strict_types=1);

namespace Zitadel\Auth\Permission;

use Zitadel\Auth\Identifier\ZitadelScope;

/**
 * Answers scope questions only.
 */
final readonly class ZitadelScopeDecider implements ZitadelDeciderInterface
{
    #[\Override]
    public function decide(array $questions): array
    {
        return array_map(static function (ZitadelQuestion $q): ZitadelAnswer {
            if (!$q->subject instanceof ZitadelScope || $q->object !== null) {
                return new ZitadelAnswer(false, 'not a scope question');
            }
            $held = $q->principal->hasScope($q->subject);

            return new ZitadelAnswer($held, $held ? 'scope held' : 'scope missing');
        }, $questions);
    }
}
