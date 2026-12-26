<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Internal;

use Nyholm\Psr7\Factory\Psr17Factory;
use Nyholm\Psr7\Request;
use Nyholm\Psr7\Response;
use PHPUnit\Framework\Attributes\DataProvider;
use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Failure\ZitadelServerRefusedException;
use Zitadel\Auth\Failure\ZitadelServerUnavailableException;
use Zitadel\Auth\Internal\Transport;
use Zitadel\Auth\Port\ZitadelHttp;
use Zitadel\Auth\Testkit\ZitadelScriptedTransport;

final class TransportTest extends TestCase
{
    #[DataProvider('privateAddresses')]
    public function testNeverSendsToAPrivateAddress(string $url): void
    {
        $client = new ZitadelScriptedTransport(static fn(): Response => new Response());
        $transport = new Transport(ZitadelHttp::from($client, new Psr17Factory()), [], static fn(): array => ['10.0.0.5']);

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
    }

    #[DataProvider('badStatuses')]
    public function testRefusesBadAnswers(int $status, string $exception): void
    {
        $client = new ZitadelScriptedTransport(static fn(): Response => new Response($status));
        $transport = new Transport(ZitadelHttp::from($client, new Psr17Factory()), ['issuer.test']);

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

    public function testRefusesAnAnswerOverOneMebibyte(): void
    {
        $client = new ZitadelScriptedTransport(static fn(): Response => new Response(200, [], str_repeat('a', 1_100_000)));
        $transport = new Transport(ZitadelHttp::from($client, new Psr17Factory()), ['issuer.test']);
        $this->expectException(ZitadelServerRefusedException::class);

        $transport->send(new Request('GET', 'https://issuer.test'));
    }
}
