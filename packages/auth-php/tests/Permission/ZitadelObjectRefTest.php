<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Permission;

use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Permission\ZitadelObjectRef;

final class ZitadelObjectRefTest extends TestCase
{
    public function testNeedsTypeAndId(): void
    {
        self::assertSame('1', new ZitadelObjectRef('order', '1')->id);
        $this->expectException(ZitadelConfigInvalidException::class);
        new ZitadelObjectRef('order', '');
    }
}
