<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Internal;

use Mcp\Schema\ResourceDefinition;
use Mcp\Schema\ResourceTemplate;
use Mcp\Schema\Tool;
use Mcp\Server\Capability\Registry;
use PHPUnit\Framework\Attributes\DataProvider;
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

    #[DataProvider('spellings')]
    public function testDoesNotLetATemplateServeAnotherSpellingOfAResource(string $resource, string $uri, bool $found): void
    {
        $registry = new Registry();
        $registry->registerResource(new ResourceDefinition($resource, 'secret', meta: ZitadelAccess::meta(roles: ['admin'])), static fn(): string => '');
        $registry->registerResourceTemplate(new ResourceTemplate((str_starts_with($resource, 'doc:') ? 'doc' : 'https') . '://{host}/{page}', 'open'), static fn(): string => '');

        self::assertSame($found, new McpRules($registry)->find('resources/read', ['uri' => $uri])['found']);
    }

    /** @return iterable<string, array{string, string, bool}> */
    public static function spellings(): iterable
    {
        $secret = 'https://docs.example.com/secret';
        yield 'trailing dot' => [$secret, 'https://docs.example.com./secret', false];
        yield 'user' => [$secret, 'https://eve@docs.example.com/secret', false];
        yield 'user and password' => [$secret, 'https://eve:pw@docs.example.com/secret', false];
        yield 'encoded at sign' => [$secret, 'https://eve%40docs.example.com/secret', false];
        yield 'default port' => [$secret, 'https://docs.example.com:443/secret', false];
        yield 'empty port' => [$secret, 'https://docs.example.com:/secret', false];
        yield 'dot and port' => [$secret, 'https://docs.example.com.:443/secret', false];
        yield 'port only on the resource' => ['https://docs.example.com:443/secret', $secret, false];
        yield 'capitals only on the resource' => ['https://Docs.example.com/secret', $secret, false];
        yield 'user in another scheme' => ['doc://docs/secret', 'doc://eve@docs/secret', false];
        yield 'another port' => [$secret, 'https://docs.example.com:8443/secret', true];
        yield 'another page' => [$secret, 'https://docs.example.com./other', true];
    }
}
