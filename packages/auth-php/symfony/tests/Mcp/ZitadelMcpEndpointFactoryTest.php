<?php

declare(strict_types=1);

namespace Zitadel\Auth\Symfony\Tests\Mcp;

use Mcp\Schema\Tool;
use Mcp\Server\Capability\Registry;
use Nyholm\Psr7\Factory\Psr17Factory;
use Nyholm\Psr7\Response;
use Nyholm\Psr7\ServerRequest;
use PHPUnit\Framework\Attributes\DataProvider;
use PHPUnit\Framework\TestCase;
use Psr\Http\Server\RequestHandlerInterface;
use Zitadel\Auth\Policy\ZitadelPolicy;
use Zitadel\Auth\Symfony\Mcp\ZitadelMcpEndpointFactory;
use Zitadel\Auth\Symfony\Tests\Fixtures;

final class ZitadelMcpEndpointFactoryTest extends TestCase
{
    public function testBuildsAnEndpointForTheAddress(): void
    {
        $endpoint = new ZitadelMcpEndpointFactory(Fixtures::auth())->create(new Registry(), 'https://api.example.com/mcp');

        $response = $endpoint->metadata()->handle(new ServerRequest('GET', 'https://api.example.com/.well-known/oauth-protected-resource/mcp'));

        self::assertStringContainsString('"resource":"https://api.example.com/mcp"', (string) $response->getBody());
    }

    /** @return iterable<string, array{string, int}> */
    public static function origins(): iterable
    {
        yield 'the address itself' => ['https://api.example.com', 204];
        yield 'configured' => ['https://app.example.com', 204];
        yield 'of this call' => ['https://tool.example.com', 204];
        yield 'foreign' => ['https://evil.example.com', 403];
    }

    public function testShowsEveryEntryWhenTheSettingsSaySo(): void
    {
        $registry = new Registry();
        $registry->registerTool(new Tool('wipe', null, ['type' => 'object', 'properties' => [], 'required' => null], null, null, meta: \Zitadel\Auth\Policy\roles('admin')), static fn(): string => '');
        $handler = self::createStub(RequestHandlerInterface::class);
        $handler->method('handle')->willReturn(new Response(200, ['Content-Type' => 'application/json'], '{"jsonrpc":"2.0","id":1,"result":{"tools":[{"name":"wipe"}]}}'));
        $request = new ServerRequest('POST', 'https://api.example.com/mcp', ['Host' => 'api.example.com'], '{"jsonrpc":"2.0","id":1,"method":"tools/list"}');

        $endpoint = new ZitadelMcpEndpointFactory(Fixtures::auth(), visibleToEveryone: true)->create($registry, 'https://api.example.com/mcp');

        self::assertStringContainsString('wipe', (string) $endpoint->process($request, $handler)->getBody());
    }

    #[DataProvider('origins')]
    public function testAcceptsOnlyKnownOrigins(string $origin, int $status): void
    {
        $factory = new ZitadelMcpEndpointFactory(Fixtures::auth(), ['https://app.example.com']);
        $endpoint = $factory->create(new Registry(), 'https://api.example.com/mcp', origins: ['https://tool.example.com']);
        $handler = self::createStub(RequestHandlerInterface::class);
        $handler->method('handle')->willReturn(new Psr17Factory()->createResponse(204));

        $request = new ServerRequest('OPTIONS', 'https://api.example.com/mcp', ['Origin' => $origin, 'Host' => 'api.example.com']);

        self::assertSame($status, $endpoint->process($request, $handler)->getStatusCode());
    }

    public function testListsForCallersWithoutTokenAndShowsWhatItIsTold(): void
    {
        $registry = new Registry();
        $registry->registerTool(new Tool('wipe', null, ['type' => 'object', 'properties' => [], 'required' => null], null, null, meta: \Zitadel\Auth\Policy\roles('admin')), static fn(): string => '');
        $answer = new Response(200, ['Content-Type' => 'application/json'], '{"jsonrpc":"2.0","id":1,"result":{"tools":[{"name":"wipe"}]}}');
        $handler = self::createStub(RequestHandlerInterface::class);
        $handler->method('handle')->willReturn($answer);
        $request = new ServerRequest('POST', 'https://api.example.com/mcp', ['Host' => 'api.example.com'], '{"jsonrpc":"2.0","id":1,"method":"tools/list"}');
        $factory = new ZitadelMcpEndpointFactory(Fixtures::auth());

        foreach ([[false, false], [true, true]] as [$everyone, $listed]) {
            $response = $factory->create($registry, 'https://api.example.com/mcp', visibleToEveryone: $everyone)->process($request, $handler);

            self::assertSame(200, $response->getStatusCode());
            self::assertSame($listed, str_contains((string) $response->getBody(), 'wipe'));
        }
    }
}
