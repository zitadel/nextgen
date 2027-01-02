<?php

declare(strict_types=1);

namespace Zitadel\Auth\Spec;

use Psr\Container\ContainerInterface;

/**
 * A small PSR-11 container: one factory for each name, and one object for each factory.
 */
final class SpecContainer implements ContainerInterface
{
    /** @var array<string, object> */
    private array $built = [];

    /** @param array<string, \Closure(self): object> $factories */
    public function __construct(private readonly array $factories) {}

    #[\Override]
    public function get(string $id): object
    {
        return $this->built[$id] ??= ($this->factories[$id] ?? throw new \LogicException('Unknown: ' . $id))($this);
    }

    #[\Override]
    public function has(string $id): bool
    {
        return isset($this->factories[$id]);
    }

    /**
     * @template T of object
     * @param class-string<T> $class
     * @return T
     */
    public function make(string $class): object
    {
        $made = $this->get($class);

        return $made instanceof $class ? $made : throw new \LogicException('Wrong type: ' . $class);
    }
}
