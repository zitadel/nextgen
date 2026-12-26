<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Credential;

use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Credential\ZitadelIdToken;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;

final class ZitadelIdTokenTest extends TestCase
{
    public function testHidesItsText(): void
    {
        $value = new ZitadelIdToken('abc123');

        self::assertSame('[redacted]', (string) $value);
        self::assertSame('abc123', $value->reveal());
    }

    public function testRefusesAnEmptyText(): void
    {
        $this->expectException(ZitadelConfigInvalidException::class);

        new ZitadelIdToken('');
    }
}
