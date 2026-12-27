<?php

declare(strict_types=1);

namespace Zitadel\Auth\Symfony\Tests\DependencyInjection;

use Mcp\Schema\Tool;
use Mcp\Server\Capability\Registry;
use Nyholm\Psr7\Response;
use Nyholm\Psr7\ServerRequest;
use PHPUnit\Framework\TestCase;
use Psr\Http\Server\RequestHandlerInterface;
use Symfony\Component\HttpClient\Psr18Client;
use Zitadel\Auth\Policy\ZitadelPolicy;
use Zitadel\Auth\Port\ZitadelFileLocker;
use Zitadel\Auth\Proof\ZitadelReplayGuard;
use Zitadel\Auth\Resource\ZitadelProtectedResource;
use Zitadel\Auth\Symfony\Mcp\ZitadelMcpEndpointFactory;
use Zitadel\Auth\Symfony\Port\ZitadelSymfonyCache;
use Zitadel\Auth\Symfony\Port\ZitadelSymfonyLocker;
use Zitadel\Auth\Symfony\Tests\Fixtures;
use Zitadel\Auth\Symfony\Tests\Kernel;
use Zitadel\Auth\Webhook\ZitadelWebhookVerifier;
use Zitadel\Auth\ZitadelAuth;

final class ZitadelServicesTest extends TestCase
{
    public function testUsesTheCacheAndLocksOfSymfony(): void
    {
        $auth = Fixtures::kernel(new Kernel())->getContainer()->get(ZitadelAuth::class);

        self::assertInstanceOf(ZitadelAuth::class, $auth);
        self::assertInstanceOf(ZitadelSymfonyCache::class, $auth->services->cache);
        self::assertInstanceOf(ZitadelSymfonyLocker::class, $auth->services->locker);
        self::assertNotInstanceOf(ZitadelFileLocker::class, $auth->services->locker);
    }

    public function testBuildsAClientAndTheResourcesOfTheConfiguration(): void
    {
        $kernel = Fixtures::kernel(new Kernel(['resources' => ['orders' => ['url' => 'https://orders.example.com']]]));

        self::assertInstanceOf(Psr18Client::class, Fixtures::service($kernel, 'zitadel.client'));
        self::assertInstanceOf(ZitadelProtectedResource::class, Fixtures::service($kernel, 'zitadel.resource.orders'));
    }

    public function testGivesTheEndpointsTheVisibilityOfTheConfiguration(): void
    {
        foreach ([false, true] as $everyone) {
            $endpoints = Fixtures::service(Fixtures::kernel(new Kernel(['mcp' => ['visible_to_everyone' => $everyone]])), ZitadelMcpEndpointFactory::class);
            self::assertInstanceOf(ZitadelMcpEndpointFactory::class, $endpoints);
            $registry = new Registry();
            $registry->registerTool(new Tool('wipe', null, ['type' => 'object', 'properties' => [], 'required' => null], null, null, meta: \Zitadel\Auth\Policy\roles('admin')), static fn(): string => '');
            $handler = self::createStub(RequestHandlerInterface::class);
            $handler->method('handle')->willReturn(new Response(200, ['Content-Type' => 'application/json'], '{"jsonrpc":"2.0","id":1,"result":{"tools":[{"name":"wipe"}]}}'));
            $request = new ServerRequest('POST', 'https://api.example.com/mcp', ['Host' => 'api.example.com'], '{"jsonrpc":"2.0","id":1,"method":"tools/list"}');

            $response = $endpoints->create($registry, 'https://api.example.com/mcp')->process($request, $handler);

            self::assertSame($everyone, str_contains((string) $response->getBody(), 'wipe'));
        }
    }

    public function testRefusesAMessageThatAnEarlierRequestAlreadyUsed(): void
    {
        $value = bin2hex(random_bytes(8));
        $first = Fixtures::service(Fixtures::kernel(new Kernel()), ZitadelReplayGuard::class);
        $second = Fixtures::service(Fixtures::kernel(new Kernel()), ZitadelReplayGuard::class);
        self::assertInstanceOf(ZitadelReplayGuard::class, $first);
        self::assertInstanceOf(ZitadelReplayGuard::class, $second);

        self::assertTrue($first->first('test', $value, 60));
        self::assertFalse($second->first('test', $value, 60));
    }

    public function testHasAWebhookVerifierOnlyWithASigningKey(): void
    {
        $with = Fixtures::kernel(new Kernel(['webhook' => ['signing_key' => 'key']]));

        self::assertInstanceOf(ZitadelWebhookVerifier::class, Fixtures::service($with, ZitadelWebhookVerifier::class));
        self::assertFalse(Fixtures::kernel(new Kernel())->getContainer()->has(ZitadelWebhookVerifier::class));
    }
}
