<?php

declare(strict_types=1);

namespace Zitadel\Auth\Internal;

use Zitadel\Auth\Failure\ZitadelConfigInvalidException;

/**
 * Holds one secret text that no formatting, logging or serialization path prints.
 *
 * @internal
 */
trait RedactsValue
{
    /**
     * Kept outside the object, so that no dump, cast or export of the object can reach the text.
     *
     * @var \WeakMap<object, string>|null
     */
    private static ?\WeakMap $values = null;

    /**
     * @throws ZitadelConfigInvalidException when the value is empty
     */
    public function __construct(#[\SensitiveParameter] string $value)
    {
        if ($value === '') {
            throw new ZitadelConfigInvalidException(self::FIELD, 'must not be empty');
        }
        self::$values ??= new \WeakMap();
        self::$values[$this] = $value;
    }

    /** The only way to read the text. */
    public function reveal(): string
    {
        return self::$values[$this] ?? throw new \LogicException('A redacted value cannot be copied.');
    }

    public function __toString(): string
    {
        return '[redacted]';
    }

    public function jsonSerialize(): string
    {
        return '[redacted]';
    }

    /** @return array{value: string} */
    public function __debugInfo(): array
    {
        return ['value' => '[redacted]'];
    }

    public function __clone()
    {
        throw new \LogicException('[redacted] values cannot be cloned.');
    }

    /** @return never */
    public function __serialize(): array
    {
        throw new \LogicException('[redacted] values cannot be serialized.');
    }

    /** @param array<array-key, mixed> $data */
    public function __unserialize(array $data): void
    {
        throw new \LogicException('[redacted] values cannot be unserialized.');
    }
}
