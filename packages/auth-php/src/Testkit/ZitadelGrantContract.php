<?php

declare(strict_types=1);

namespace Zitadel\Auth\Testkit;

use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Grant\ZitadelGrantInterface;

/**
 * The rules of a grant.
 *
 * Extend this class and return your implementation from the factory.
 */
abstract class ZitadelGrantContract extends TestCase
{
    abstract protected function createGrant(): ZitadelGrantInterface;

    public function testNamesItsGrantTypeAndSendsNoEmptyValue(): void
    {
        $parameters = $this->createGrant()->parameters();

        self::assertArrayHasKey('grant_type', $parameters);
        self::assertNotContains('', $parameters);
        self::assertArrayNotHasKey('client_secret', $parameters, 'The credential proves the client.');
    }
}
