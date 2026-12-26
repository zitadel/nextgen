<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\AuthZen;

use PHPUnit\Framework\TestCase;
use Zitadel\Auth\AuthZen\ZitadelEntity;

final class ZitadelEntityTest extends TestCase
{
    public function testKeepsTypeAndId(): void
    {
        self::assertSame(['order', '1'], [new ZitadelEntity('order', '1')->type, new ZitadelEntity('order', '1')->id]);
    }
}
