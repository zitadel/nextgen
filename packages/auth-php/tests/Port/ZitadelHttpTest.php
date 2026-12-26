<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Port;

use Nyholm\Psr7\Factory\Psr17Factory;
use PHPUnit\Framework\TestCase;
use Psr\Http\Client\ClientInterface;
use Zitadel\Auth\Port\ZitadelHttp;

final class ZitadelHttpTest extends TestCase
{
    public function testUsesOneFactoryForEveryKind(): void
    {
        $client = self::createStub(ClientInterface::class);
        $factory = new Psr17Factory();
        $http = ZitadelHttp::from($client, $factory);

        self::assertSame($client, $http->client);
        self::assertSame($factory, $http->requestFactory);
        self::assertSame($factory, $http->responseFactory);
        self::assertSame($factory, $http->streamFactory);
        self::assertSame($factory, $http->uriFactory);
    }
}
