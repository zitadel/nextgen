<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Policy;

use Mcp\Schema\Prompt;
use Mcp\Schema\PromptArgument;
use Mcp\Schema\ResourceDefinition;
use Mcp\Schema\Tool;
use Mcp\Server\Capability\Registry;
use PHPUnit\Framework\Attributes\DataProvider;
use Zitadel\Auth\Identifier\ZitadelResourceUrl;
use Zitadel\Auth\Policy\ZitadelMcpEndpoint;
use Zitadel\Auth\Tests\McpTestCase;

final class MessageTest extends McpTestCase
{
    #[DataProvider('refusesProvider')]
    public function testRefuses(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure(self): void}> */
    public static function refusesProvider(): iterable
    {
        foreach (self::badMessages() as $name => $row) {
            yield 'refused: ' . self::named($name, $row) => [static fn(self $t) => $t->refusesABadRequest(...$row)];
        }
        foreach ([
            '[{"method":"ping"}]',
            '{"method":"ping","method":"tools/call"}',
            '{"method":"ping","Method":"tools/call"}',
            '{"Method":"tools/call"}',
            '{"method":"tools/call","params":{"Name":"x"}}',
            '{"method":"tools/call","params":{"name":"a","arguments":{"t":1,"t":2}}}',
            '{"method":1}',
            '{"method":"ping"} {}',
            '',
        ] as $body) {
            yield 'refuses ' . $body => [static fn(self $t) => $t->refusesTheBody($body, 400)];
        }
        yield 'refuses the argument number 9007199254740993.0' => [static fn(self $t) => $t->refusesTheBody('{"params":{"arguments":{"n":9007199254740993.0}}}', 400)];
        yield 'refuses the argument number 1.00000000000000001' => [static fn(self $t) => $t->refusesTheBody('{"params":{"arguments":{"n":1.00000000000000001}}}', 400)];
        yield 'refuses the argument number 1e-400' => [static fn(self $t) => $t->refusesTheBody('{"params":{"arguments":{"n":1e-400}}}', 400)];
        yield 'refuses the argument number 1.5e-9223372036854775808' => [static fn(self $t) => $t->refusesTheBody('{"params":{"arguments":{"n":1.5e-9223372036854775808}}}', 400)];
        yield 'refuses the fraction that loses digits 1.0000000000000001' => [static fn(self $t) => $t->refusesTheBody('{"params":{"arguments":{"n":1.0000000000000001}}}', 400)];
        yield 'refuses the fraction that loses digits 0.1000000000000000000001' => [static fn(self $t) => $t->refusesTheBody('{"params":{"arguments":{"n":0.1000000000000000000001}}}', 400)];
        yield 'refuses the fraction that loses digits 1.5000000000000001e0' => [static fn(self $t) => $t->refusesTheBody('{"params":{"arguments":{"n":1.5000000000000001e0}}}', 400)];
        yield 'refuses a number that loses digits outside the arguments' => [static fn(self $t) => $t->refusesTheBody('{"params":{"_meta":{"id":9007199254740993}}}', 400)];
        yield 'refuses a task ID that is a number' => [static fn(self $t) => $t->refusesTheBody('{"method":"tasks/get","params":{"taskId":1}}', 400)];
    }

    public function testRefusesAStringThatNeverEnds(): void
    {
        $started = hrtime(true);

        $this->refusesTheBody('"' . str_repeat('\\"', 20_000), 400);
        self::assertLessThan(1_000_000_000, hrtime(true) - $started);
    }

    #[DataProvider('parseAgreesWithTheServerCases')]
    public function testParseAgreesWithTheServer(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure(self): void}> */
    public static function parseAgreesWithTheServerCases(): iterable
    {
        foreach ([
            ['tools/call', ['name' => 'a', 'ref' => ['name' => 'b']], 200],
            ['prompts/get', ['name' => 'a', 'ref' => ['type' => 'ref/prompt', 'name' => 'b']], 200],
            ['completion/complete', ['ref' => ['type' => 'ref/prompt', 'name' => 'b']], 403],
            ['resources/read', ['uri' => 'file:///a', 'ref' => ['uri' => 'file:///b']], 200],
        ] as [$method, $params, $status]) {
            yield $method => [static fn(self $t) => $t->readsTheNameAsTheServerDoes($method, $params, $status)];
        }
        foreach ([
            'another case' => ['tools/call', 'list', ['ListId' => 'x']],
            'another case below' => ['tools/call', 'list', ['filter' => ['SIZE' => 1]]],
            'a look-alike letter' => ['tools/call', 'list', ["li\u{17F}tId" => 'x']],
            'a prompt argument' => ['prompts/get', 'ask', ['Topic' => 'x']],
        ] as $label => [$method, $name, $arguments]) {
            yield 'argument: ' . $label => [static fn(self $t) => $t->checksTheArguments($method, $name, $arguments, 400)];
        }
        yield 'argument: an unknown name' => [static fn(self $t) => $t->checksTheArguments('tools/call', 'list', ['listId' => 'x', 'Other' => 1], 200)];
    }

    private function refusesABadRequest(string $body, string $host, int $status): void
    {
        $seen = null;
        $response = $this->endpoint()->process($this->message($body)->withHeader('Host', $host), $this->handler($seen));

        self::assertSame($status, $response->getStatusCode());
        self::assertNull($seen);
    }

    /** @return iterable<string, array{string, string, int}> */
    public static function badMessages(): iterable
    {
        yield 'batch' => ['[{"method":"ping"}]', 'mcp.example.com', 400];
        yield 'not json' => ['x', 'mcp.example.com', 400];
        yield 'too long' => ['{"a":"' . str_repeat('a', 70_000) . '"}', 'mcp.example.com', 413];
        yield 'another host' => ['{}', 'evil.test', 421];
    }

    public function testKeepsTheCaseOfToolArguments(): void
    {
        $seen = null;

        self::assertSame(200, $this->endpoint()->process($this->call('open', ['Name' => 'data', 'team_id' => 'a']), $this->handler($seen))->getStatusCode());
        $sent = json_decode((string) $seen?->getBody(), true, 512, JSON_THROW_ON_ERROR);
        self::assertIsArray($sent);
        self::assertIsArray($sent['params']);
        self::assertSame(['Name' => 'data', 'team_id' => 'a'], $sent['params']['arguments']);
    }

    public function testKeepsExactArgumentNumbers(): void
    {
        $seen = null;

        self::assertSame(200, $this->endpoint()->process($this->call('open', ['n' => [1.0, 1e30, -1.5e30, 0.0, 0.30000000000000004]]), $this->handler($seen))->getStatusCode());
        $sent = json_decode((string) $seen?->getBody(), true, 512, JSON_THROW_ON_ERROR);
        self::assertIsArray($sent);
        self::assertIsArray($sent['params']);
        self::assertIsArray($sent['params']['arguments']);
        self::assertSame([1.0, 1e30, -1.5e30, 0.0, 0.30000000000000004], $sent['params']['arguments']['n']);
    }

    private function refusesTheBody(string $body, int $status): void
    {
        $seen = null;

        self::assertSame($status, $this->endpoint()->process($this->message($body), $this->handler($seen))->getStatusCode());
        self::assertNull($seen);
    }

    /** @param array<string, mixed> $params */
    private function readsTheNameAsTheServerDoes(string $method, array $params, int $status): void
    {
        $registry = new Registry();
        $registry->registerTool($this->tool('a'), static fn(): string => '');
        $registry->registerTool($this->tool('b', ['roles' => ['admin']]), static fn(): string => '');
        $registry->registerPrompt(new Prompt('a'), static fn(): string => '');
        $registry->registerPrompt(new Prompt('b', meta: \Zitadel\Auth\Policy\roles('admin')), static fn(): string => '');
        $registry->registerResource(new ResourceDefinition('file:///a', 'a'), static fn(): string => '');
        $registry->registerResource(new ResourceDefinition('file:///b', 'b', meta: \Zitadel\Auth\Policy\roles('admin')), static fn(): string => '');
        $endpoint = new ZitadelMcpEndpoint($this->auth(), $registry, new ZitadelResourceUrl(self::URL));
        self::assertSame($status, $this->send($endpoint, $this->bearer(), $method, $params)->getStatusCode());
    }

    /** @param array<array-key, mixed> $arguments */
    private function checksTheArguments(string $method, string $name, array $arguments, int $status): void
    {
        $registry = new Registry();
        $registry->registerTool(
            new Tool('list', null, ['type' => 'object', 'properties' => ['listId' => ['type' => 'string'], 'filter' => ['type' => 'object', 'properties' => ['size' => ['type' => 'integer']]]], 'required' => null], null, null),
            static fn(): string => '',
        );
        $registry->registerPrompt(new Prompt('ask', arguments: [new PromptArgument('topic')]), static fn(): string => '');
        $endpoint = new ZitadelMcpEndpoint($this->auth(), $registry, new ZitadelResourceUrl(self::URL));

        self::assertSame($status, $this->send($endpoint, $this->bearer(), $method, ['name' => $name, 'arguments' => $arguments])->getStatusCode());
    }
}
