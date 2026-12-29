<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Token;

use Nyholm\Psr7\Request;
use Nyholm\Psr7\Response;
use Nyholm\Psr7\Stream;
use PHPUnit\Framework\Attributes\DataProvider;
use PHPUnit\Framework\TestCase;
use Psr\Http\Message\RequestInterface;
use Psr\Http\Message\ResponseInterface;
use Zitadel\Auth\Credential\ZitadelAccessToken;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Proof\ZitadelDPoPSender;
use Zitadel\Auth\Proof\ZitadelProofSenderInterface;
use Zitadel\Auth\Testkit\ZitadelScriptedTransport;
use Zitadel\Auth\Tests\DpopKeys;
use Zitadel\Auth\Tests\DpopServer;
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
    public function testNeverSendsTheTokenToAnotherOrigin(string $url, ?string $header, bool $signed = false): void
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

    public function testClientSendsAProofAndTheNonce(): void
    {
        $server = new DpopServer(static fn(RequestInterface $request): ResponseInterface => DpopServer::proof($request)->get('nonce') === 'n-1'
            ? new Response(200)
            : new Response(401, ['DPoP-Nonce' => 'n-1', 'WWW-Authenticate' => 'DPoP error="use_dpop_nonce"']));
        $client = $this->boundClient($server);
        $request = new Request('POST', 'https://api.test/x', body: 'order');

        self::assertSame(200, $client->sendRequest($request)->getStatusCode());
        self::assertCount(2, $server->requests);
        $sent = array_last($server->requests);
        self::assertNotNull($sent);
        self::assertSame('DPoP t', $sent->getHeaderLine('Authorization'));
        self::assertSame('order', (string) $sent->getBody());
        // The nonce is kept for the next call.
        $client->sendRequest($request);
        self::assertCount(3, $server->requests);
        $jtis = array_map(static fn(RequestInterface $one): string => DpopServer::proof($one)->string('jti') ?? '', $server->requests);
        self::assertCount(3, array_unique($jtis));
    }

    public function testTriesOnlyOnceMore(): void
    {
        $server = new DpopServer(static fn(): ResponseInterface => new Response(401, ['DPoP-Nonce' => 'n-1', 'WWW-Authenticate' => 'DPoP error="use_dpop_nonce"']));

        self::assertSame(401, $this->boundClient($server)->sendRequest(new Request('GET', 'https://api.test/always'))->getStatusCode());
        self::assertCount(2, $server->requests);
    }

    public function testANonSeekableBodyIsSentOnlyOnce(): void
    {
        $server = new DpopServer(static fn(): ResponseInterface => new Response(401, ['DPoP-Nonce' => 'n-1', 'WWW-Authenticate' => 'DPoP error="use_dpop_nonce"']));
        $pair = stream_socket_pair(STREAM_PF_UNIX, STREAM_SOCK_STREAM, STREAM_IPPROTO_IP);
        if ($pair === false) {
            self::fail('No socket pair could be made.');
        }
        [$reader, $writer] = $pair;
        fwrite($writer, 'order');
        fclose($writer);
        $request = new Request('POST', 'https://api.test/x', body: new Stream($reader));

        self::assertSame(401, $this->boundClient($server)->sendRequest($request)->getStatusCode());
        self::assertCount(1, $server->requests);
    }

    public function testAProofNeverGoesToAnotherOrigin(): void
    {
        $server = new DpopServer(static fn(): ResponseInterface => new Response(200));

        $this->boundClient($server)->sendRequest(new Request('GET', 'https://evil.example/x', ['Authorization' => 'Bearer caller']));

        $sent = array_last($server->requests);
        self::assertNotNull($sent);
        self::assertFalse($sent->hasHeader('DPoP'));
        self::assertFalse($sent->hasHeader('Authorization'));
    }

    private function boundClient(DpopServer $server): ZitadelAuthorizedClient
    {
        $source = new class implements ZitadelTokenSourceInterface {
            public function token(): ZitadelAccessToken
            {
                return new ZitadelAccessToken('t');
            }
        };

        return new ZitadelAuthorizedClient($server, $source, ['https://api.test'], new ZitadelDPoPSender(DpopKeys::es256()));
    }
}
