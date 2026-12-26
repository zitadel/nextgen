<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\AuthZen;

use PHPUnit\Framework\TestCase;
use Zitadel\Auth\AuthZen\ZitadelIdEncoding;

final class ZitadelIdEncodingTest extends TestCase
{
    public function testHasTheNames(): void
    {
        self::assertSame(['none', 'openfga'], array_column(ZitadelIdEncoding::cases(), 'value'));
    }
}
