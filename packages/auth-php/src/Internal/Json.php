<?php

declare(strict_types=1);

namespace Zitadel\Auth\Internal;

/**
 * Reads and writes JSON objects with checked types.
 *
 * @internal
 */
final class Json
{
    /**
     * Null when the text is not one JSON object.
     *
     * @return array<string, mixed>|null
     */
    public static function object(#[\SensitiveParameter] string $json): ?array
    {
        $value = json_decode($json, false, 64);

        return $value instanceof \stdClass ? self::toArray($value) : null;
    }

    /** @param array<array-key, mixed> $value */
    public static function encode(array $value): string
    {
        return json_encode($value, JSON_THROW_ON_ERROR | JSON_UNESCAPED_SLASHES);
    }

    /**
     * A string, or a list of strings; anything else gives an empty list.
     *
     * @return list<string>
     */
    public static function strings(mixed $value): array
    {
        if (is_string($value)) {
            return [$value];
        }

        return is_array($value) && array_is_list($value) ? array_values(array_filter($value, is_string(...))) : [];
    }

    /** @return array<string, mixed>|null */
    public static function map(mixed $value): ?array
    {
        if (!is_array($value)) {
            return null;
        }
        $map = [];
        foreach ($value as $key => $entry) {
            $map[(string) $key] = $entry;
        }

        return $map;
    }

    /** @return array<string, mixed> */
    private static function toArray(\stdClass $object): array
    {
        $map = [];
        foreach (get_object_vars($object) as $key => $value) {
            $map[(string) $key] = self::value($value);
        }

        return $map;
    }

    private static function value(mixed $value): mixed
    {
        if ($value instanceof \stdClass) {
            return self::toArray($value);
        }

        return is_array($value) ? array_map(self::value(...), $value) : $value;
    }
}
