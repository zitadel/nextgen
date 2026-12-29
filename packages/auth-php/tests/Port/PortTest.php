<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Port;

use Nyholm\Psr7\Factory\Psr17Factory;
use OpenTelemetry\API\Instrumentation\Configurator;
use OpenTelemetry\SDK\Trace\ImmutableSpan;
use OpenTelemetry\SDK\Trace\SpanExporter\InMemoryExporter;
use OpenTelemetry\SDK\Trace\SpanProcessor\SimpleSpanProcessor;
use OpenTelemetry\SDK\Trace\TracerProvider;
use PHPUnit\Framework\Attributes\DataProvider;
use PHPUnit\Framework\TestCase;
use Psr\Clock\ClockInterface;
use Psr\Http\Client\ClientInterface;
use Psr\Log\NullLogger;
use Random\Engine\Secure;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Failure\ZitadelStoreUnavailableException;
use Zitadel\Auth\Failure\ZitadelTryAgainException;
use Zitadel\Auth\Internal\SystemClock;
use Zitadel\Auth\Internal\Telemetry;
use Zitadel\Auth\Port\ZitadelAddOutcome;
use Zitadel\Auth\Port\ZitadelFileLocker;
use Zitadel\Auth\Port\ZitadelHttpClient;
use Zitadel\Auth\Port\ZitadelMemoryCache;
use Zitadel\Auth\Port\ZitadelQuota;
use Zitadel\Auth\Port\ZitadelServices;
use Zitadel\Auth\Testkit\ZitadelFixedClock;
use Zitadel\Auth\ZitadelAuthOptions;

final class PortTest extends TestCase
{
    #[DataProvider('expiries')]
    public function testMemoryCacheExpires(int $after, ?string $want): void
    {
        $clock = new ZitadelFixedClock(1000);
        $cache = new ZitadelMemoryCache(clock: $clock);
        $cache->put('a', 'one', 10);
        $clock->advance($after);

        self::assertSame($want, $cache->get('a'));
    }

    /** @return iterable<string, array{int, ?string}> */
    public static function expiries(): iterable
    {
        yield 'the second before the end' => [9, 'one'];
        yield 'at the end' => [10, null];
    }

    #[DataProvider('additions')]
    public function testMemoryCacheAddIfAbsent(?int $after, bool $want): void
    {
        $clock = new ZitadelFixedClock(1000);
        $cache = new ZitadelMemoryCache(clock: $clock);
        if ($after !== null) {
            $cache->addIfAbsent('a', 60);
            $clock->advance($after);
        }

        self::assertSame($want, $cache->addIfAbsent('a', 60));
    }

    /** @return iterable<string, array{?int, bool}> */
    public static function additions(): iterable
    {
        yield 'a new key' => [null, true];
        yield 'a key that is there' => [0, false];
        yield 'a key that expired' => [3600, true];
    }

    #[DataProvider('memoryCacheRefusesWhenFullCases')]
    public function testMemoryCacheRefusesWhenFull(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure}> */
    public static function memoryCacheRefusesWhenFullCases(): iterable
    {
        yield 'a new key by add' => [static function (): void {
            $clock = new ZitadelFixedClock(1000);
            $cache = new ZitadelMemoryCache(2, $clock);
            self::assertTrue($cache->addIfAbsent('a', 60));
            $cache->put('value', 'v', 60);
            try {
                $cache->addIfAbsent('b', 60);
                self::fail('A full cache took a new key.');
            } catch (ZitadelStoreUnavailableException) {
            }
        }];
        yield 'a new key by put' => [static function (): void {
            $clock = new ZitadelFixedClock(1000);
            $cache = new ZitadelMemoryCache(2, $clock);
            self::assertTrue($cache->addIfAbsent('a', 60));
            $cache->put('value', 'v', 60);
            try {
                $cache->put('b', 'v', 60);
                self::fail('A full cache took a new key.');
            } catch (ZitadelStoreUnavailableException) {
            }
        }];
        yield 'keeps the key that is there' => [static function (): void {
            $clock = new ZitadelFixedClock(1000);
            $cache = new ZitadelMemoryCache(2, $clock);
            self::assertTrue($cache->addIfAbsent('a', 60));
            $cache->put('value', 'v', 60);
            self::assertFalse($cache->addIfAbsent('a', 60));
        }];
        yield 'writes a key that is there' => [static function (): void {
            $clock = new ZitadelFixedClock(1000);
            $cache = new ZitadelMemoryCache(2, $clock);
            self::assertTrue($cache->addIfAbsent('a', 60));
            $cache->put('value', 'v', 60);
            $cache->put('value', 'w', 60);
            self::assertSame('w', $cache->get('value'));
        }];
        yield 'expired entries make room' => [static function (): void {
            $clock = new ZitadelFixedClock(1000);
            $cache = new ZitadelMemoryCache(2, $clock);
            self::assertTrue($cache->addIfAbsent('a', 60));
            $cache->put('value', 'v', 60);
            $clock->advance(60);
            self::assertTrue($cache->addIfAbsent('b', 60));
        }];
        yield 'a size of zero' => [static function (self $t): void {
            $t->expectException(ZitadelConfigInvalidException::class);
            new ZitadelMemoryCache(0);
        }];
    }

    public function testMemoryCacheLimitsAnOwnerRefusesANewKeyAtTheLimitAndStillFindsAUsedOne(): void
    {
        $cache = new ZitadelMemoryCache(clock: new ZitadelFixedClock(1000));
        $quota = new ZitadelQuota('alice', 2);

        self::assertSame(ZitadelAddOutcome::Added, $cache->addWithinLimit('a', 10, $quota));
        self::assertSame(ZitadelAddOutcome::Added, $cache->addWithinLimit('b', 10, $quota));
        self::assertSame(ZitadelAddOutcome::OverLimit, $cache->addWithinLimit('c', 10, $quota));
        self::assertSame(ZitadelAddOutcome::Present, $cache->addWithinLimit('a', 10, $quota));
    }

    public function testMemoryCacheLimitsAnOwnerDoesNotLimitAnotherOwner(): void
    {
        $cache = new ZitadelMemoryCache(clock: new ZitadelFixedClock(1000));
        $cache->addWithinLimit('a', 10, new ZitadelQuota('alice', 1));

        self::assertSame(ZitadelAddOutcome::Added, $cache->addWithinLimit('b', 10, new ZitadelQuota('bob', 1)));
    }

    public function testMemoryCacheLimitsAnOwnerFreesRoomAsKeysExpire(): void
    {
        $clock = new ZitadelFixedClock(1000);
        $cache = new ZitadelMemoryCache(clock: $clock);
        $quota = new ZitadelQuota('alice', 2);
        $cache->addWithinLimit('a', 1, $quota);
        $cache->addWithinLimit('b', 5, $quota);
        $clock->advance(1);
        self::assertSame(ZitadelAddOutcome::Added, $cache->addWithinLimit('c', 10, $quota));
        self::assertSame(ZitadelAddOutcome::OverLimit, $cache->addWithinLimit('d', 10, $quota));
        $clock->advance(4);
        self::assertSame(ZitadelAddOutcome::Added, $cache->addWithinLimit('d', 10, $quota));
    }

    public function testMemoryCacheLimitsAnOwnerFailsClosedWhenTheWholeCacheIsFull(): void
    {
        $cache = new ZitadelMemoryCache(1, new ZitadelFixedClock(1000));
        $quota = new ZitadelQuota('alice', 2);
        $cache->addWithinLimit('a', 10, $quota);
        $this->expectException(ZitadelStoreUnavailableException::class);

        $cache->addWithinLimit('b', 10, $quota);
    }

    #[DataProvider('memoryLockerRunsOneAtATimeCases')]
    public function testMemoryLockerRunsOneAtATime(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure}> */
    public static function memoryLockerRunsOneAtATimeCases(): iterable
    {
        yield 'runs every job' => [static function (): void {
            $locker = new ZitadelFileLocker();
            $count = 0;
            for ($i = 0; $i < 50; $i++) {
                $locker->withLock('count', 5, 0, static function () use (&$count): bool {
                    $count++;

                    return true;
                });
            }
            self::assertSame(50, $count);
        }];
        yield 'a failed job releases the lock' => [static function (): void {
            $locker = new ZitadelFileLocker();
            try {
                $locker->withLock('failing', 5, 0, static function (): never {
                    throw new \DomainException();
                });
            } catch (\Throwable $e) {
                self::assertInstanceOf(\DomainException::class, $e);
            }
            self::assertSame(3, $locker->withLock('failing', 5, 0, static fn(): int => 3));
        }];
        yield 'a folder that cannot be used' => [static function (self $t): void {
            $t->expectException(ZitadelStoreUnavailableException::class);
            new ZitadelFileLocker('/nonexistent/zitadel')->withLock('a', 5, 0, static fn(): bool => true);
        }];
    }

    public function testMemoryLockerWaiterGivesUp(): void
    {
        $locker = new ZitadelFileLocker();
        $this->expectException(ZitadelTryAgainException::class);

        $locker->withLock('busy', 5, 0, static fn(): bool => $locker->withLock('busy', 5, 1, static fn(): bool => true));
    }

    public function testAWaiterThatGivesUpKeepsTheLockForTheNextJob(): void
    {
        $locker = new ZitadelFileLocker();

        $locker->withLock('busy', 5, 0, function () use ($locker): bool {
            $this->givesUp(static fn(): bool => $locker->withLock('busy', 5, 1, static fn(): bool => true));
            $this->givesUp(static fn(): bool => $locker->withLock('busy', 5, 0, static fn(): bool => true));

            return true;
        });

        self::assertSame(2, $locker->withLock('busy', 5, 0, static fn(): int => 2));
    }

    /** @param \Closure(): mixed $job */
    private function givesUp(\Closure $job): void
    {
        try {
            $job();
        } catch (ZitadelTryAgainException) {
            return;
        }
        self::fail('A waiter got the lock while another job held it.');
    }

    #[DataProvider('withDefaultsCases')]
    public function testWithDefaults(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure}> */
    public static function withDefaultsCases(): iterable
    {
        yield 'options' => [static function (): void {
            $options = new ZitadelAuthOptions();
            self::assertInstanceOf(SystemClock::class, $options->clock);
            self::assertInstanceOf(Secure::class, $options->random);
            self::assertInstanceOf(ZitadelFileLocker::class, $options->locker);
            self::assertInstanceOf(NullLogger::class, $options->logger);
        }];
        yield 'one factory serves every role' => [static function (self $t): void {
            $client = self::createStub(ClientInterface::class);
            $factory = new Psr17Factory();
            $http = ZitadelHttpClient::from($client, $factory);
            self::assertSame($client, $http->client);
            self::assertSame($factory, $http->requestFactory);
            self::assertSame($factory, $http->responseFactory);
            self::assertSame($factory, $http->streamFactory);
            self::assertSame($factory, $http->uriFactory);
        }];
        yield 'services keep their parts' => [static function (self $t): void {
            $http = ZitadelHttpClient::from(self::createStub(ClientInterface::class), new Psr17Factory());
            $clock = self::createStub(ClockInterface::class);
            $random = new Secure();
            $cache = new ZitadelMemoryCache();
            $locker = new ZitadelFileLocker();
            $logger = new NullLogger();
            $services = new ZitadelServices($http, $clock, $random, $cache, $locker, $logger);
            self::assertSame(
                [$http, $clock, $random, $cache, $locker, $logger],
                [$services->http, $services->clock, $services->random, $services->cache, $services->locker, $services->logger],
            );
        }];
    }

    #[DataProvider('observeCases')]
    public function testObserve(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure}> */
    public static function observeCases(): iterable
    {
        yield 'runs the job without a tracer' => [static function (): void {
            self::assertSame(1, Telemetry::span('zitadel.login.start', [], static fn(): int => 1));
        }];
        yield 'records the span' => [static function (): void {
            $exporter = new InMemoryExporter();
            $scope = Configurator::create()
                ->withTracerProvider(new TracerProvider(new SimpleSpanProcessor($exporter)))
                ->activate();
            try {
                self::assertSame(2, Telemetry::span('zitadel.login.start', [], static fn(): int => 2));
            } finally {
                $scope->detach();
            }
            $names = [];
            foreach ($exporter->getSpans() as $span) {
                self::assertInstanceOf(ImmutableSpan::class, $span);
                $names[] = $span->getName();
            }
            self::assertSame(['zitadel.login.start'], $names);
        }];
    }
}
