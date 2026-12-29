<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Internal;

use Nyholm\Psr7\Factory\Psr17Factory;
use Nyholm\Psr7\Request;
use Nyholm\Psr7\Response;
use PHPUnit\Framework\Attributes\DataProvider;
use PHPUnit\Framework\TestCase;
use Psr\Http\Message\RequestInterface;
use Zitadel\Auth\Failure\ZitadelServerRefusedException;
use Zitadel\Auth\Failure\ZitadelServerUnavailableException;
use Zitadel\Auth\Internal\PinnedClient;
use Zitadel\Auth\Internal\Transport;
use Zitadel\Auth\Port\ZitadelHttpClient;
use Zitadel\Auth\Testkit\ZitadelScriptedTransport;

final class TransportTest extends TestCase
{
    #[DataProvider('privateAddresses')]
    public function testNeverSendsToAPrivateAddress(string $url): void
    {
        $client = new ZitadelScriptedTransport(static fn(): Response => new Response());
        $transport = new Transport(ZitadelHttpClient::from($client, new Psr17Factory()), [], static fn(): array => ['10.0.0.5']);

        try {
            $transport->send(new Request('GET', $url));
            self::fail('The address was accepted.');
        } catch (ZitadelServerRefusedException) {
            self::assertSame([], $client->requests);
        }
    }

    /** @return iterable<array{string}> */
    public static function privateAddresses(): iterable
    {
        yield ['http://public.example.com'];
        yield ['https://inside.example.com'];
        yield ['https://169.254.169.254/latest'];
        yield ['https://[::ffff:8.8.8.8]/'];
    }

    #[DataProvider('badStatuses')]
    public function testRefusesBadAnswers(int $status, string $exception): void
    {
        $client = new ZitadelScriptedTransport(static fn(): Response => new Response($status));
        $transport = new Transport(ZitadelHttpClient::from($client, new Psr17Factory()), ['issuer.test']);

        try {
            $transport->send(new Request('GET', 'https://issuer.test'));
            self::fail('The answer was accepted.');
        } catch (\Exception $e) {
            self::assertSame($exception, $e::class);
        }
    }

    /** @return iterable<array{int, class-string}> */
    public static function badStatuses(): iterable
    {
        yield [302, ZitadelServerRefusedException::class];
        yield [429, ZitadelServerUnavailableException::class];
        yield [500, ZitadelServerUnavailableException::class];
    }

    public function testSendsTheRequestAndKeepsTheStatusHeadersAndBody(): void
    {
        $client = new ZitadelScriptedTransport(static fn(RequestInterface $request): Response => new Response(
            201,
            ['Content-Type' => 'text/plain', 'X-Echo' => $request->getMethod()],
            $request->getHeaderLine('Authorization') . ':' . (string) $request->getBody(),
        ));
        $transport = new Transport(ZitadelHttpClient::from($client, new Psr17Factory()), ['issuer.test']);

        [$status, $body, $response] = $transport->send(new Request('POST', 'https://issuer.test/token', ['Authorization' => 'Bearer t'], 'grant'));

        self::assertSame(201, $status);
        self::assertSame('POST', $response->getHeaderLine('X-Echo'));
        self::assertSame('text/plain', $response->getHeaderLine('Content-Type'));
        self::assertSame('Bearer t:grant', $body);
    }

    public function testRefusesAnAnswerOverOneMebibyte(): void
    {
        $dialled = [];
        $app = new ZitadelScriptedTransport(static fn(): Response => new Response());
        $pinned = new Transport(
            ZitadelHttpClient::from($app, new Psr17Factory()),
            [],
            static fn(): array => ['93.184.216.34'],
            static function (RequestInterface $request, string $address) use (&$dialled): Response {
                $dialled[] = [$request->getUri()->getHost(), $address];

                return new Response(200, [], 'ok');
            },
        );
        // A host of a remote document is dialled at the checked address, not by its name.
        $pinned->send(new Request('GET', 'https://public.example.com'));
        self::assertSame([['public.example.com', '93.184.216.34']], $dialled);
        self::assertSame([], $app->requests);

        $client = new ZitadelScriptedTransport(static fn(): Response => new Response(200, [], str_repeat('a', 1_100_000)));
        $transport = new Transport(ZitadelHttpClient::from($client, new Psr17Factory()), ['issuer.test']);
        $this->expectException(ZitadelServerRefusedException::class);

        $transport->send(new Request('GET', 'https://issuer.test'));
    }

    public function testGivesUpAnAnswerThatTakesTooLong(): void
    {
        $transport = new Transport(
            ZitadelHttpClient::from(new ZitadelScriptedTransport(static fn(): Response => new Response()), new Psr17Factory()),
            [],
            static fn(): array => ['93.184.216.34'],
            static fn(): Response => new Response(200, [], 'ok'),
            0.0,
        );
        $this->expectException(ZitadelServerUnavailableException::class);

        $transport->send(new Request('GET', 'https://public.example.com'));
    }

    public function testHoldsTheTimeLimitOfABoundedTransportForATrustedHost(): void
    {
        $client = new ZitadelScriptedTransport(static fn(): Response => new Response(200, [], 'ok'));
        $transport = new Transport(ZitadelHttpClient::from($client, new Psr17Factory()), ['pdp.test'], timeout: 0.0, bounded: true);
        $this->expectException(ZitadelServerUnavailableException::class);

        $transport->send(new Request('GET', 'https://pdp.test'));
    }

    public function testReadsTheHeadOfAnAnswerAndLeavesTheBody(): void
    {
        $stream = self::answer("HTTP/1.1 100 Continue\r\n\r\nHTTP/1.1 200 OK\r\nX-A: b\r\n\r\nbody");

        self::assertSame(['HTTP/1.1 200 OK', 'X-A: b'], PinnedClient::head($stream, microtime(true) + 5));
        self::assertSame('body', stream_get_contents($stream));
    }

    public function testGivesUpAHeadAfterTheDeadline(): void
    {
        $this->expectException(ZitadelServerUnavailableException::class);

        PinnedClient::head(self::answer("HTTP/1.1 200 OK\r\n\r\n"), microtime(true) - 1);
    }

    /** @return resource */
    private static function answer(string $text)
    {
        $stream = fopen('php://memory', 'r+b');
        self::assertIsResource($stream);
        fwrite($stream, $text);
        rewind($stream);

        return $stream;
    }
}
