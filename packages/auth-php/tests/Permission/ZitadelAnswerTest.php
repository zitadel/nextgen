<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Permission;

use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Permission\ZitadelAnswer;

final class ZitadelAnswerTest extends TestCase
{
    public function testKeepsTheReason(): void
    {
        self::assertSame('why', new ZitadelAnswer(false, 'why')->reason);
    }
}
