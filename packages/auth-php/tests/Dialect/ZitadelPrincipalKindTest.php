<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Dialect;

use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Dialect\ZitadelPrincipalKind;

final class ZitadelPrincipalKindTest extends TestCase
{
    public function testHasTheWireNames(): void
    {
        self::assertSame(['user', 'service'], array_column(ZitadelPrincipalKind::cases(), 'value'));
    }
}
