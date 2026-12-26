<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests;

use Zitadel\Auth\Internal\Json;

/**
 * The files of `../auth-testdata/vectors`, which every Zitadel auth library runs.
 */
final class Vectors
{
    /** @return array<string, mixed> */
    public static function file(string $name): array
    {
        $json = file_get_contents(__DIR__ . '/../../auth-testdata/vectors/' . $name . '.json');

        return Json::object($json === false ? '' : $json)
            ?? throw new \RuntimeException('The vector file cannot be read: ' . $name);
    }

    /** @return iterable<string, array{array<string, mixed>}> */
    public static function cases(string $name, string $list = 'cases'): iterable
    {
        $entries = self::file($name)[$list] ?? null;
        foreach (is_array($entries) ? $entries : [] as $index => $entry) {
            $case = Json::map($entry) ?? throw new \RuntimeException('A case is not an object: ' . $name);
            yield (is_string($case['name'] ?? null) ? $case['name'] : (string) $index) => [$case];
        }
    }

    public static function text(mixed $value): string
    {
        return is_string($value) ? $value : throw new \RuntimeException('The vector holds no text.');
    }

    public static function number(mixed $value): int
    {
        return is_int($value) ? $value : throw new \RuntimeException('The vector holds no number.');
    }
}
