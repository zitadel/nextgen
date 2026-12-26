<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Token;

use Nyholm\Psr7\Request;
use Nyholm\Psr7\Response;
use PHPUnit\Framework\Attributes\DataProvider;
use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Credential\ZitadelAccessToken;
use Zitadel\Auth\Testkit\ZitadelScriptedTransport;
use Zitadel\Auth\Token\ZitadelAuthorizedClient;
use Zitadel\Auth\Token\ZitadelTokenSourceInterface;

final class ZitadelAuthorizedClientTest extends TestCase
{
    #[DataProvider('targets')]
    public function testSendsTheTokenOnlyToItsOrigin(string $url, string $header): void
    {
        $inner = new ZitadelScriptedTransport(static fn(): Response => new Response());
        $source = new class implements ZitadelTokenSourceInterface {
            public function token(): ZitadelAccessToken
            {
                return new ZitadelAccessToken('t');
            }
        };
        new ZitadelAuthorizedClient($inner, $source, ['https://api.test'])
            ->sendRequest(new Request('GET', $url, ['Authorization' => 'Bearer caller']));

        self::assertSame($header, $inner->requests[0]->getHeaderLine('Authorization'));
    }

    /** @return iterable<array{string, string}> */
    public static function targets(): iterable
    {
        yield ['https://api.test/x', 'Bearer t'];
        yield ['https://API.test:443/x', 'Bearer t'];
        yield ['http://api.test/x', ''];
        yield ['https://api.test:8443/x', ''];
        yield ['https://api.test.evil.example/x', ''];
    }
}
