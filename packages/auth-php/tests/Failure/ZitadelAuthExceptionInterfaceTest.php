<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Failure;

use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Failure\ZitadelAuthExceptionInterface;

final class ZitadelAuthExceptionInterfaceTest extends TestCase
{
    public function testIsThrowable(): void
    {
        self::assertContains(\Throwable::class, class_implements(ZitadelAuthExceptionInterface::class));
    }
}
