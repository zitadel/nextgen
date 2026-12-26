<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Internal;

use OpenTelemetry\API\Instrumentation\Configurator;
use OpenTelemetry\SDK\Trace\SpanExporter\InMemoryExporter;
use OpenTelemetry\SDK\Trace\SpanProcessor\SimpleSpanProcessor;
use OpenTelemetry\SDK\Trace\TracerProvider;
use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Failure\ZitadelLoginRequiredException;
use Zitadel\Auth\Internal\Telemetry;

final class TelemetryTest extends TestCase
{
    public function testRecordsTheErrorCodeAndNoMessage(): void
    {
        $exporter = new InMemoryExporter();
        $scope = Configurator::create()
            ->withTracerProvider(new TracerProvider(new SimpleSpanProcessor($exporter)))
            ->activate();
        try {
            Telemetry::span('zitadel.test', [], static fn(): never => throw new ZitadelLoginRequiredException());
        } catch (ZitadelLoginRequiredException) {
        } finally {
            $scope->detach();
        }
        $span = $exporter->getSpans()[0] ?? null;
        self::assertInstanceOf(\OpenTelemetry\SDK\Trace\SpanDataInterface::class, $span);
        self::assertSame(['zitadel.error.code' => 'login_required'], $span->getAttributes()->toArray());
        self::assertSame([], $span->getEvents());
    }
}
