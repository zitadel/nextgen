<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Logout;

use Nyholm\Psr7\Factory\Psr17Factory;
use Nyholm\Psr7\Response;
use Nyholm\Psr7\ServerRequest;
use PHPUnit\Framework\Attributes\DataProvider;
use Psr\Http\Message\ServerRequestInterface;
use Psr\Log\NullLogger;
use Zitadel\Auth\Identifier\ZitadelClientId;
use Zitadel\Auth\Identifier\ZitadelIssuer;
use Zitadel\Auth\Identifier\ZitadelServerSessionId;
use Zitadel\Auth\Identifier\ZitadelSessionId;
use Zitadel\Auth\Identifier\ZitadelUserId;
use Zitadel\Auth\Internal\Json;
use Zitadel\Auth\Jose\ZitadelKeySet;
use Zitadel\Auth\Jose\ZitadelPublicKey;
use Zitadel\Auth\Jose\ZitadelStandardAlgorithms;
use Zitadel\Auth\Logout\ZitadelBackChannelReceiver;
use Zitadel\Auth\Metadata\ZitadelDiscovery;
use Zitadel\Auth\Port\ZitadelFileLocker;
use Zitadel\Auth\Port\ZitadelHttp;
use Zitadel\Auth\Port\ZitadelMemoryCache;
use Zitadel\Auth\Port\ZitadelServices;
use Zitadel\Auth\Session\ZitadelMemoryStore;
use Zitadel\Auth\Session\ZitadelUserSessionRecord;
use Zitadel\Auth\Testkit\ZitadelFixedClock;
use Zitadel\Auth\Testkit\ZitadelScriptedTransport;
use Zitadel\Auth\Tests\AuthTestCase;
use Zitadel\Auth\Tests\Vectors;

final class ZitadelBackChannelReceiverTest extends AuthTestCase
{
    private const array EVENTS = ['http://schemas.openid.net/event/backchannel-logout' => []];

    private ZitadelMemoryStore $store;

    public function testEndsTheSessionOnce(): void
    {
        $receiver = $this->receiver();
        $message = $this->message([]);

        self::assertSame(200, $receiver->receive($message)->getStatusCode());
        self::assertNull($this->store->read(new ZitadelSessionId('local')));
        self::assertSame(400, $receiver->receive($message)->getStatusCode());
    }

    /** @param array<string, mixed> $claims */
    #[DataProvider('refused')]
    public function testRefusesABadMessage(array $claims): void
    {
        self::assertSame(400, $this->receiver()->receive($this->message($claims))->getStatusCode());
        self::assertNotNull($this->store->read(new ZitadelSessionId('local')));
    }

    /** @return iterable<string, array{array<string, mixed>}> */
    public static function refused(): iterable
    {
        yield 'nonce' => [['nonce' => 'n']];
        yield 'no event' => [['events' => []]];
        yield 'audience' => [['aud' => 'other']];
        yield 'no id' => [['jti' => null]];
        yield 'no subject' => [['sid' => null]];
    }

    public function testAnswersOnlyPost(): void
    {
        self::assertSame(405, $this->receiver()->receive($this->request())->getStatusCode());
    }

    private function receiver(): ZitadelBackChannelReceiver
    {
        $this->store = new ZitadelMemoryStore();
        $this->store->create(new ZitadelUserSessionRecord(new ZitadelSessionId('local'), new ZitadelUserId('u'), 'd', 9, new ZitadelServerSessionId('sid-1')));
        $keys = new ZitadelKeySet(new ZitadelDiscovery($this->issuer->issuer, $this->http(), $this->cache), $this->http(), $this->cache);

        return new ZitadelBackChannelReceiver($this->auth()->services, $keys, $this->store, $this->issuer->issuer, new ZitadelClientId(self::CLIENT), ZitadelStandardAlgorithms::all());
    }

    /** @param array<string, mixed> $claims */
    private function message(array $claims): ServerRequestInterface
    {
        $token = $this->issuer->sign(
            [...['aud' => self::CLIENT, 'jti' => 'j1', 'sid' => 'sid-1', 'events' => self::EVENTS], ...$claims],
            $this->clock->now()->getTimestamp(),
            'logout+jwt',
        );

        return $this->request(method: 'POST')->withParsedBody(['logout_token' => $token]);
    }

    /** @return iterable<string, array{array<string, mixed>}> */
    public static function shared(): iterable
    {
        return Vectors::cases('logout');
    }

    /** @param array<string, mixed> $case */
    #[DataProvider('shared')]
    public function testJudgesTheSharedVectors(array $case): void
    {
        $file = Vectors::file('logout');
        $issuer = new ZitadelIssuer(Vectors::text($file['issuer']));
        $clock = new ZitadelFixedClock(new \DateTimeImmutable('@' . Vectors::number($file['now'])));
        $factory = new Psr17Factory();
        $http = ZitadelHttp::from(new ZitadelScriptedTransport(static fn(): Response => new Response()), $factory);
        $cache = new ZitadelMemoryCache(clock: $clock);
        $services = new ZitadelServices($http, $clock, new \Random\Engine\Secure(), $cache, new ZitadelFileLocker(), new NullLogger());
        $keys = new ZitadelKeySet(
            new ZitadelDiscovery($issuer, $http, $cache),
            $http,
            $cache,
            [],
            array_values(array_map(
                static fn(mixed $k): ZitadelPublicKey => ZitadelPublicKey::fromJwk(Json::map($k) ?? []),
                (array) (Json::map($file['jwks'])['keys'] ?? []),
            )),
        );
        $receiver = new ZitadelBackChannelReceiver($services, $keys, new ZitadelMemoryStore(), $issuer, new ZitadelClientId(Vectors::text($file['clientId'])), ZitadelStandardAlgorithms::all());
        $request = new ServerRequest('POST', 'https://app.example.com/auth/backchannel-logout')
            ->withParsedBody(['logout_token' => Vectors::text($case['token'])]);

        self::assertSame($case['accepted'] === true ? 200 : 400, $receiver->receive($request)->getStatusCode());
    }
}
