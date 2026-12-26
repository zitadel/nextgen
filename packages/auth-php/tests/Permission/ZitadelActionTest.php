<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Permission;

use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Permission\ZitadelAction;

final class ZitadelActionTest extends TestCase
{
    public function testIsItsName(): void
    {
        self::assertSame('orders.refund', (string) new ZitadelAction('orders.refund'));
        $this->expectException(ZitadelConfigInvalidException::class);
        new ZitadelAction('');
    }
}
