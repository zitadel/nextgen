<?php

declare(strict_types=1);

namespace Zitadel\Auth\Testkit;

use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Token\ZitadelTokenSourceInterface;

/**
 * The rules of a token source.
 *
 * Extend this class and return your implementation from the factory.
 */
abstract class ZitadelTokenSourceContract extends TestCase
{
    abstract protected function createSource(): ZitadelTokenSourceInterface;

    public function testGivesATokenEveryTime(): void
    {
        $source = $this->createSource();

        self::assertNotSame('', $source->token()->reveal());
        self::assertNotSame('', $source->token()->reveal());
    }
}
