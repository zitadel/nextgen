<?php

declare(strict_types=1);

namespace Zitadel\Auth\Laravel\Tests\Mcp;

use GuzzleHttp\Psr7\Response;
use GuzzleHttp\Psr7\ServerRequest;
use Mcp\Schema\Tool;
use Mcp\Server\Capability\Registry;
use Orchestra\Testbench\TestCase;
use PHPUnit\Framework\Attributes\DataProvider;
use Psr\Http\Message\ResponseInterface;
use Psr\Http\Message\ServerRequestInterface;
use Psr\Http\Server\RequestHandlerInterface;
use Zitadel\Auth\Laravel\Mcp\ZitadelMcpEndpointFactory;
use Zitadel\Auth\Laravel\ZitadelServiceProvider;
use Zitadel\Auth\Policy\ZitadelPolicy;

final class ZitadelMcpEndpointFactoryTest extends TestCase
{
    #[\Override]
    protected function getPackageProviders($app): array
    {
        return [ZitadelServiceProvider::class];
    }

    #[\Override]
    protected function defineEnvironment($app): void
    {
        config()->set('zitadel.issuer', 'https://issuer.example.com');
        config()->set('zitadel.client_id', 'app');
        config()->set('zitadel.mcp.origins', ['https://app.example.com']);
    }

    public function testShowsEveryEntryWhenTheSettingsSaySo(): void
    {
        config()->set('zitadel.mcp.visible_to_everyone', true);
        $registry = new Registry();
        $registry->registerTool(new Tool('wipe', null, ['type' => 'object', 'properties' => [], 'required' => null], null, null, meta: \Zitadel\Auth\Policy\roles('admin')), static fn(): string => '');
        $handler = self::createStub(RequestHandlerInterface::class);
        $handler->method('handle')->willReturn(new Response(200, ['Content-Type' => 'application/json'], '{"jsonrpc":"2.0","id":1,"result":{"tools":[{"name":"wipe"}]}}'));
        $request = new ServerRequest('POST', 'https://mcp.example.com/mcp', ['Host' => 'mcp.example.com'], '{"jsonrpc":"2.0","id":1,"method":"tools/list"}');

        $endpoint = app(ZitadelMcpEndpointFactory::class)->create($registry, 'https://mcp.example.com/mcp');

        self::assertStringContainsString('wipe', (string) $endpoint->process($request, $handler)->getBody());
    }

    #[DataProvider('origins')]
    public function testBuildsAnEndpointWithTheOriginsOfTheSettings(string $origin, int $status): void
    {
        $endpoint = app(ZitadelMcpEndpointFactory::class)->create(new Registry(), 'https://mcp.example.com/mcp');
        $request = new ServerRequest('OPTIONS', 'https://mcp.example.com/mcp', ['Origin' => $origin]);
        $handler = new class implements RequestHandlerInterface {
            #[\Override]
            public function handle(ServerRequestInterface $request): ResponseInterface
            {
                return new Response(204);
            }
        };

        self::assertSame($status, $endpoint->process($request, $handler)->getStatusCode());
    }

    /** @return iterable<string, array{string, int}> */
    public static function origins(): iterable
    {
        yield 'listed' => ['https://app.example.com', 204];
        yield 'another' => ['https://evil.test', 403];
    }

    public function testListsForCallersWithoutTokenAndShowsWhatItIsTold(): void
    {
        $registry = new Registry();
        $registry->registerTool(new Tool('wipe', null, ['type' => 'object', 'properties' => [], 'required' => null], null, null, meta: \Zitadel\Auth\Policy\roles('admin')), static fn(): string => '');
        $answer = new Response(200, ['Content-Type' => 'application/json'], '{"jsonrpc":"2.0","id":1,"result":{"tools":[{"name":"wipe"}]}}');
        $handler = self::createStub(RequestHandlerInterface::class);
        $handler->method('handle')->willReturn($answer);
        $request = new ServerRequest('POST', 'https://api.example.com/mcp', ['Host' => 'api.example.com'], '{"jsonrpc":"2.0","id":1,"method":"tools/list"}');
        $factory = app(ZitadelMcpEndpointFactory::class);

        foreach ([[false, false], [true, true]] as [$everyone, $listed]) {
            $response = $factory->create($registry, 'https://api.example.com/mcp', visibleToEveryone: $everyone)->process($request, $handler);

            self::assertSame(200, $response->getStatusCode());
            self::assertSame($listed, str_contains((string) $response->getBody(), 'wipe'));
        }
    }
}
