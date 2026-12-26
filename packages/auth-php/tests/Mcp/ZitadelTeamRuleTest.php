<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Mcp;

use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Mcp\ZitadelTeamRule;

final class ZitadelTeamRuleTest extends TestCase
{
    public function testWritesOnlyWhatIsSet(): void
    {
        self::assertSame(['required' => true], new ZitadelTeamRule()->jsonSerialize());
        self::assertSame(['argument' => 't'], new ZitadelTeamRule('t', false)->jsonSerialize());
    }
}
