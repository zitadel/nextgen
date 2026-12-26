<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Mcp;

use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Failure\ZitadelCallbackInvalidException;
use Zitadel\Auth\Mcp\ZitadelUrlAnswer;

final class ZitadelUrlAnswerTest extends TestCase
{
    public function testCompletesOnlyAQuestion(): void
    {
        self::assertNull(new ZitadelUrlAnswer(true)->result());
        $this->expectException(ZitadelCallbackInvalidException::class);

        new ZitadelUrlAnswer(true)->complete();
    }
}
