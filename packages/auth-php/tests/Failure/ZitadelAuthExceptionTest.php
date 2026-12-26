<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Failure;

use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Failure\ZitadelServerRefusedException;

final class ZitadelAuthExceptionTest extends TestCase
{
    public function testKeepsServerDetailsOutOfTheMessage(): void
    {
        $cause = new \RuntimeException('network');
        $error = new ZitadelServerRefusedException('Refused.', $cause, 'RFC 9126', 'invalid_request', 'echoed input');

        self::assertSame('Refused.', $error->getMessage());
        self::assertSame($cause, $error->getPrevious());
        self::assertSame('RFC 9126', $error->standard);
        self::assertSame('invalid_request', $error->serverError);
        self::assertSame('echoed input', $error->serverDescription);
    }
}
