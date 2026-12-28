<?php

declare(strict_types=1);

namespace Zitadel\Auth\Jose;

use Zitadel\Auth\Internal\Json;

/**
 * The claims of a token, read with checked types. A claim of the wrong type reads as missing.
 */
final readonly class ZitadelClaims
{
    /** @param array<string, mixed> $values */
    public function __construct(private array $values) {}

    /** @return array<string, mixed> */
    public function all(): array
    {
        return $this->values;
    }

    public function get(string $name): mixed
    {
        return $this->values[$name] ?? null;
    }

    /** Null when missing, not a string, or empty. */
    public function string(string $name): ?string
    {
        $value = $this->get($name);

        return is_string($value) && $value !== '' ? $value : null;
    }

    public function time(string $name): ?int
    {
        $value = $this->get($name);

        // The largest time that each Zitadel library reads.
        return (is_int($value) || is_float($value)) && abs($value) < 1e15 ? (int) $value : null;
    }

    /** @return list<string> a string claim gives a list with one entry */
    public function strings(string $name): array
    {
        return Json::strings($this->get($name));
    }

    /** @return array<string, mixed>|null */
    public function map(string $name): ?array
    {
        return Json::map($this->get($name));
    }
}
