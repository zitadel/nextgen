<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Mcp;

use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Mcp\ZitadelLoginRule;

final class ZitadelLoginRuleTest extends TestCase
{
    public function testWritesOnlyWhatIsSet(): void
    {
        self::assertSame([], new ZitadelLoginRule()->jsonSerialize());
        self::assertSame(['mfa' => true, 'maxAgeSeconds' => 5], new ZitadelLoginRule(true, 5)->jsonSerialize());
    }
}
