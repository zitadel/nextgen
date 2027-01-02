<?php

declare(strict_types=1);

namespace Zitadel\Auth\Testkit;

use PHPUnit\Framework\TestCase;
use Psr\Http\Message\ServerRequestInterface;
use Zitadel\Auth\Guard\ZitadelGuardInterface;
use Zitadel\Auth\Guard\ZitadelProceed;

/**
 * The rules of a guard.
 *
 * Extend this class and return your implementation from the factory.
 */
abstract class ZitadelGuardContract extends TestCase
{
    abstract protected function createGuard(): ZitadelGuardInterface;

    /** A request without any credential. */
    abstract protected function createRequest(): ServerRequestInterface;

    public function testStopsARequestWithoutCredentials(): void
    {
        $result = $this->createGuard()->decide($this->createRequest());

        self::assertNotInstanceOf(ZitadelProceed::class, $result);
    }
}
