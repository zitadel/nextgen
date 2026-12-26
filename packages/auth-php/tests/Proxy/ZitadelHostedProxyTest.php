<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Proxy;

use PHPUnit\Framework\Attributes\DataProvider;
use Zitadel\Auth\Credential\ZitadelSecret;
use Zitadel\Auth\Identifier\ZitadelProjectId;
use Zitadel\Auth\Proxy\ZitadelHostedProxy;
use Zitadel\Auth\Session\ZitadelHostedSession;
use Zitadel\Auth\Tests\AuthTestCase;

final class ZitadelHostedProxyTest extends AuthTestCase
{
    #[DataProvider('refused')]
    public function testPassesOnlyItsOwnPaths(string $path): void
    {
        self::assertSame(404, $this->proxy()->handle($this->request(path: $path))->getStatusCode());
        self::assertSame([], $this->issuer->requests);
    }

    /** @return iterable<array{string}> */
    public static function refused(): iterable
    {
        yield ['/__nextgen/admin'];
        yield ['/__nextgen/oauth/other/token'];
        yield ['/__nextgen/api/v1/../admin'];
        yield ['/__nextgen/api/v1/%2e%2e/admin'];
    }

    public function testAddsTheProjectSecretOnlyToItsOwnExchange(): void
    {
        $this->issuer->answer('/api/v1/projects/p/sessions/exchange', []);
        $exchange = $this->request(method: 'POST', path: '/__nextgen/api/v1/projects/p/sessions/exchange');

        $this->proxy()->handle($exchange->withHeader('Sec-Fetch-Site', 'same-origin'));
        self::assertSame('Bearer s', array_last($this->issuer->requests)?->getHeaderLine('Authorization'));
        $this->proxy()->handle($exchange->withHeader('Sec-Fetch-Site', 'cross-site'));
        self::assertSame('', array_last($this->issuer->requests)->getHeaderLine('Authorization'));
    }

    private function proxy(): ZitadelHostedProxy
    {
        $hosted = new ZitadelHostedSession(new ZitadelProjectId('p'), new ZitadelSecret('s'), $this->http(), $this->clock);

        return new ZitadelHostedProxy($hosted, $this->issuer->issuer, new \Uri\Rfc3986\Uri('https://app.example.com'), $this->http());
    }
}
