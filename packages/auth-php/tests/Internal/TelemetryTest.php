<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Internal;

use OpenTelemetry\API\Instrumentation\Configurator;
use OpenTelemetry\SDK\Metrics\MeterProvider;
use OpenTelemetry\SDK\Metrics\MetricReader\ExportingReader;
use OpenTelemetry\SDK\Trace\SpanExporter\InMemoryExporter;
use OpenTelemetry\SDK\Trace\SpanProcessor\SimpleSpanProcessor;
use OpenTelemetry\SDK\Trace\TracerProvider;
use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Failure\ZitadelLoginRequiredException;
use Zitadel\Auth\Internal\Telemetry;
use Zitadel\Auth\Telemetry\ZitadelAttributes;

final class TelemetryTest extends TestCase
{
    public function testTheSpanCarriesItsAttributesAndTheDurationOfItsOperation(): void
    {
        $exporter = new InMemoryExporter();
        $metrics = new \OpenTelemetry\SDK\Metrics\MetricExporter\InMemoryExporter();
        $reader = new ExportingReader($metrics);
        $scope = Configurator::create()
            ->withTracerProvider(new TracerProvider(new SimpleSpanProcessor($exporter)))
            ->withMeterProvider(MeterProvider::builder()->addReader($reader)->build())
            ->activate();
        try {
            Telemetry::span('zitadel.token.request', [], static function (\Closure $set): void {
                $set('zitadel.grant.type', 'client_credentials');
            });
            $reader->collect();
        } finally {
            $scope->detach();
        }
        $span = $exporter->getSpans()[0] ?? null;
        self::assertInstanceOf(\OpenTelemetry\SDK\Trace\SpanDataInterface::class, $span);
        self::assertSame(['zitadel.grant.type' => 'client_credentials'], $span->getAttributes()->toArray());
        $operations = [];
        foreach ($metrics->collect() as $metric) {
            self::assertSame(ZitadelAttributes::METRIC_DURATION, $metric->name);
            self::assertInstanceOf(\OpenTelemetry\SDK\Metrics\Data\Histogram::class, $metric->data);
            foreach ($metric->data->dataPoints as $point) {
                $operations[] = $point->attributes->get(ZitadelAttributes::OPERATION);
            }
        }
        self::assertSame(['zitadel.token.request'], $operations);
    }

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
