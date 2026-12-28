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

    /**
     * The objects of a list for a data provider. The name of each data set ends with the
     * reference of the case, which `RecordsVectors` records when the test passed.
     *
     * @return iterable<string, array{array<string, mixed>}>
     */
    public static function cases(string $name, string $list = 'cases'): iterable
    {
        foreach (self::entries($name, $list) as $label => $entry) {
            yield $label => [self::map($label, $entry)];
        }
    }

    /**
     * The entries of a list that are not all objects, for a data provider, named like `cases`.
     *
     * @return iterable<string, array{mixed}>
     */
    public static function values(string $name, string $list): iterable
    {
        foreach (self::entries($name, $list) as $label => $entry) {
            yield $label => [$entry];
        }
    }

    /**
     * The texts of a list for a data provider, named like `cases`.
     *
     * @return iterable<string, array{string}>
     */
    public static function texts(string $name, string $list): iterable
    {
        foreach (self::entries($name, $list) as $label => $entry) {
            yield $label => [self::text($entry)];
        }
    }

    /**
     * The objects of a list for a loop inside a test. A case is recorded when the loop asks for
     * the next one, so a case that failed or was not reached is not.
     *
     * @return iterable<string, array<string, mixed>>
     */
    public static function each(string $name, string $list = 'cases'): iterable
    {
        foreach (self::entries($name, $list) as $label => $entry) {
            yield $label => self::map($label, $entry);
            self::passed($label);
        }
    }

    /**
     * The texts of a list for a loop inside a test, recorded like `each`.
     *
     * @return iterable<string, string>
     */
    public static function eachText(string $name, string $list): iterable
    {
        foreach (self::entries($name, $list) as $label => $entry) {
            yield $label => self::text($entry);
            self::passed($label);
        }
    }

    /** Records that the case with this reference passed. A label without one records nothing. */
    public static function passed(string $label): void
    {
        if (preg_match('/ @([a-z0-9_]+\.json#.*)$/sD', $label, $found) !== 1) {
            return;
        }
        $directory = __DIR__ . '/../test-output';
        if (!is_dir($directory) && !mkdir($directory, recursive: true) && !is_dir($directory)) {
            throw new \RuntimeException('The record of the vectors cannot be written.');
        }
        file_put_contents($directory . '/vectors.txt', $found[1] . "\n", FILE_APPEND | LOCK_EX);
    }

    /**
     * The entries of one list, by a label that ends with `@file.json#section/id`.
     *
     * @return iterable<string, mixed>
     */
    private static function entries(string $name, string $list): iterable
    {
        $entries = self::file($name);
        foreach (explode('.', $list) as $key) {
            $entries = is_array($entries) ? ($entries[$key] ?? null) : null;
        }
        if (!is_array($entries)) {
            throw new \RuntimeException('There is no such list: ' . $name . '#' . $list);
        }
        foreach ($entries as $index => $entry) {
            $named = is_array($entry) && is_string($entry['name'] ?? null);
            $id = $named ? $entry['name'] : (string) $index;
            yield sprintf('%s @%s.json#%s/%s', $id, $name, $list, $id) => $entry;
        }
    }

    /** @return array<string, mixed> */
    private static function map(string $label, mixed $entry): array
    {
        return Json::map($entry) ?? throw new \RuntimeException('A case is not an object: ' . $label);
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
