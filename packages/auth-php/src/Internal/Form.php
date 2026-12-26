<?php

declare(strict_types=1);

namespace Zitadel\Auth\Internal;

/**
 * The form and query encoding of the protocol. A list repeats its name, such as
 * `resource=a&resource=b`, and never becomes `resource[0]=a`.
 *
 * @internal
 */
final class Form
{
    /**
     * @param array<string, string|list<string>> $parameters
     * @param \PHP_QUERY_RFC1738|\PHP_QUERY_RFC3986 $type
     */
    public static function encode(#[\SensitiveParameter] array $parameters, int $type): string
    {
        $pairs = [];
        foreach ($parameters as $name => $values) {
            foreach ((array) $values as $value) {
                $pairs[] = http_build_query([$name => $value], '', '&', $type);
            }
        }

        return implode('&', $pairs);
    }
}
