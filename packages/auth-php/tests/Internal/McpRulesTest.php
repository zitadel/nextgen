<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Internal;

use Mcp\Schema\Tool;
use Mcp\Server\Capability\Registry;
use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Internal\McpRules;
use Zitadel\Auth\Mcp\ZitadelAccess;

final class McpRulesTest extends TestCase
{
    public function testFindsToolsAndSaysWhenOneIsMissing(): void
    {
        $registry = new Registry();
        $registry->registerTool(
            new Tool('t', null, ['type' => 'object', 'properties' => [], 'required' => null], null, null, meta: ZitadelAccess::meta(['a'])),
            static fn(): string => '',
        );
        $rules = new McpRules($registry);

        self::assertTrue($rules->find('tools/call', ['name' => 't'])['found']);
        self::assertFalse($rules->find('tools/call', ['name' => 'x'])['found']);
        self::assertFalse($rules->find('resources/read', ['uri' => 'x://y'])['found']);
        self::assertTrue($rules->find('ping', [])['found']);
        self::assertSame(['a'], $rules->scopes());
    }
}
