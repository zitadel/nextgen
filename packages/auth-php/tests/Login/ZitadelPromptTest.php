<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Login;

use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Login\ZitadelPrompt;

final class ZitadelPromptTest extends TestCase
{
    public function testHasTheWireNames(): void
    {
        self::assertSame(['none', 'login', 'consent', 'select_account', 'create'], array_column(ZitadelPrompt::cases(), 'value'));
    }
}
