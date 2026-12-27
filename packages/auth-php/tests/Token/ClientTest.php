<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Token;

use Nyholm\Psr7\Request;
use Nyholm\Psr7\Response;
use PHPUnit\Framework\Attributes\DataProvider;
use PHPUnit\Framework\TestCase;
use Psr\Http\Message\RequestInterface;
use Zitadel\Auth\Credential\ZitadelAccessToken;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Proof\ZitadelProofSenderInterface;
use Zitadel\Auth\Testkit\ZitadelScriptedTransport;
use Zitadel\Auth\Token\ZitadelAuthorizedClient;
use Zitadel\Auth\Token\ZitadelTokenSourceInterface;

final class ClientTest extends TestCase
{
    private ZitadelScriptedTransport $inner;

    #[\Override]
    protected function setUp(): void
    {
        $this->inner = new ZitadelScriptedTransport(static fn(): Response => new Response());
    }

    #[DataProvider('origins')]
    public function testClientSendsTheTokenToOneOriginOnly(string $url, ?string $header, bool $signed = false): void
    {
        if ($header === null) {
            $this->expectException(ZitadelConfigInvalidException::class);
        }
        try {
            $this->client($signed)->sendRequest(new Request('GET', $url, ['Authorization' => 'Bearer caller']));
        } finally {
            // The token never goes over plain HTTP, even to a listed origin.
            self::assertCount($header === null ? 0 : 1, $this->inner->requests);
        }

        self::assertSame($header, array_last($this->inner->requests)?->getHeaderLine('Authorization'));
        self::assertSame($signed ? 't' : '', array_last($this->inner->requests)?->getHeaderLine('Proof'));
    }

    /** @return iterable<string, array{0: string, 1: ?string, 2?: bool}> */
    public static function origins(): iterable
    {
        yield 'a listed origin' => ['https://api.test/x', 'Bearer t'];
        yield 'capitals and the default port' => ['https://API.test:443/x', 'Bearer t'];
        yield 'plain loopback' => ['http://127.0.0.1:8080/x', 'Bearer t'];
        yield 'another scheme' => ['http://api.test/x', ''];
        yield 'another port' => ['https://api.test:8443/x', ''];
        yield 'a longer host' => ['https://api.test.evil.example/x', ''];
        yield 'plain HTTP to a listed origin' => ['http://plain.example.com/x', null];
        yield 'with a proof of the sender' => ['https://api.test/x', 'Bearer t', true];
    }

    private function client(bool $signed): ZitadelAuthorizedClient
    {
        $source = new class implements ZitadelTokenSourceInterface {
            public function token(): ZitadelAccessToken
            {
                return new ZitadelAccessToken('t');
            }
        };
        $proof = new class implements ZitadelProofSenderInterface {
            public function prove(RequestInterface $request, ?ZitadelAccessToken $token, ?string $nonce = null): RequestInterface
            {
                return $request->withHeader('Proof', (string) $token?->reveal());
            }
        };

        return new ZitadelAuthorizedClient($this->inner, $source, ['https://api.test', 'http://plain.example.com', 'http://127.0.0.1:8080'], $signed ? $proof : null);
    }
}
