<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Proof;

use OpenTelemetry\API\Instrumentation\Configurator;
use OpenTelemetry\SDK\Metrics\Data\Sum;
use OpenTelemetry\SDK\Metrics\MeterProvider;
use OpenTelemetry\SDK\Metrics\MetricExporter\InMemoryExporter;
use OpenTelemetry\SDK\Metrics\MetricReader\ExportingReader;
use PHPUnit\Framework\Attributes\DataProvider;
use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Failure\ZitadelProofLimitReachedException;
use Zitadel\Auth\Failure\ZitadelStoreUnavailableException;
use Zitadel\Auth\Port\ZitadelCacheInterface;
use Zitadel\Auth\Port\ZitadelMemoryCache;
use Zitadel\Auth\Port\ZitadelQuota;
use Zitadel\Auth\Proof\ZitadelReplayGuard;
use Zitadel\Auth\Telemetry\ZitadelAttributes;

final class ReplayTest extends TestCase
{
    #[DataProvider('replayGuardCases')]
    public function testReplayGuard(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure}> */
    public static function replayGuardCases(): iterable
    {
        yield 'accepts a value once for each kind' => [static function (): void {
            $guard = new ZitadelReplayGuard(new ZitadelMemoryCache(2));
            self::assertTrue($guard->first('jti', 'a', 60));
            self::assertFalse($guard->first('jti', 'a', 60));
            self::assertTrue($guard->first('other', 'a', 60));
        }];
        yield 'the first use' => [static function (): void {
            $guard = new ZitadelReplayGuard(new ZitadelMemoryCache(2));
            self::assertTrue($guard->first('jti', 'a', 60));
        }];
        yield 'a second use' => [static function (): void {
            $guard = new ZitadelReplayGuard(new ZitadelMemoryCache(2));
            $guard->first('jti', 'a', 60);
            self::assertFalse($guard->first('jti', 'a', 60));
        }];
        yield 'another kind is another value' => [static function (): void {
            $guard = new ZitadelReplayGuard(new ZitadelMemoryCache(2));
            $guard->first('jti', 'a', 60);
            self::assertTrue($guard->first('other', 'a', 60));
        }];
        yield 'fails closed when the cache is full' => [static function (self $t): void {
            $guard = new ZitadelReplayGuard(new ZitadelMemoryCache(2));
            $guard->first('jti', 'a', 60);
            $guard->first('other', 'a', 60);
            $t->expectException(ZitadelStoreUnavailableException::class);
            $guard->first('jti', 'b', 60);
        }];
    }

    public function testRefusesANewValueOfAnOwnerAtTheLimit(): void
    {
        $guard = new ZitadelReplayGuard(new ZitadelMemoryCache());
        $quota = new ZitadelQuota('alice', 1);
        self::assertTrue($guard->first('jti', 'a', 60, $quota));

        try {
            $guard->first('jti', 'b', 60, $quota);
            self::fail('A value over the limit passed.');
        } catch (ZitadelProofLimitReachedException $e) {
            self::assertSame(429, $e->errorCode->httpStatus());
        }
        self::assertFalse($guard->first('jti', 'a', 60, $quota));
    }

    public function testCountsEachRepeatedProofByItsKind(): void
    {
        $exporter = new InMemoryExporter();
        $reader = new ExportingReader($exporter);
        $provider = MeterProvider::builder()->addReader($reader)->build();
        $scope = Configurator::create()->withMeterProvider($provider)->activate();
        try {
            $guard = new ZitadelReplayGuard(new ZitadelMemoryCache());
            $quota = new ZitadelQuota('alice', 2);
            $guard->first('webhook', 'x', 60);
            $guard->first('webhook', 'x', 60);
            $guard->first('dpop', 'x', 60, $quota);
            $guard->first('dpop', 'x', 60, $quota);
            $guard->first('dpop', 'y', 60, $quota);
            $reader->collect();
        } finally {
            $scope->detach();
        }
        $counts = [];
        foreach ($exporter->collect() as $metric) {
            if ($metric->name !== ZitadelAttributes::METRIC_REPEATED_PROOFS || !$metric->data instanceof Sum) {
                continue;
            }
            foreach ($metric->data->dataPoints as $point) {
                $kind = $point->attributes->get(ZitadelAttributes::PROOF_KIND);
                self::assertIsString($kind);
                $counts[$kind] = $point->value;
            }
        }

        self::assertEqualsCanonicalizing(['dpop' => 1, 'webhook' => 1], $counts);
    }

    public function testFailsClosedOnAnAnswerThatItDoesNotKnow(): void
    {
        $cache = self::createStub(ZitadelCacheInterface::class);
        $cache->method('addWithinLimit')->willReturnCallback(static fn(): mixed => true);
        $this->expectException(ZitadelStoreUnavailableException::class);

        new ZitadelReplayGuard($cache)->first('jti', 'a', 60, new ZitadelQuota('alice', 1));
    }
}
