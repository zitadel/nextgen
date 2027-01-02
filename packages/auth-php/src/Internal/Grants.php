<?php

declare(strict_types=1);

namespace Zitadel\Auth\Internal;

use Zitadel\Auth\Identifier\ZitadelResourceUrl;
use Zitadel\Auth\Identifier\ZitadelScope;

/**
 * The optional fields that several grants share.
 *
 * @internal
 */
final class Grants
{
    /**
     * @param list<ZitadelScope> $scopes
     * @return array<non-empty-string, string>
     */
    public static function optional(array $scopes, ?ZitadelResourceUrl $resource): array
    {
        $fields = [];
        if ($scopes !== []) {
            $fields['scope'] = implode(' ', array_map(static fn(ZitadelScope $s): string => $s->value, $scopes));
        }
        if ($resource !== null) {
            $fields['resource'] = $resource->value;
        }

        return $fields;
    }
}
