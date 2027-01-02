<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Telemetry;

use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Telemetry\ZitadelAttributes;

final class TelemetryTest extends TestCase
{
    public function testNamesSevenDifferentMetricsOfTheLibrary(): void
    {
        $metrics = [];
        $values = [];
        foreach (new \ReflectionClass(ZitadelAttributes::class)->getConstants() as $name => $value) {
            self::assertIsString($value);
            $values[] = $value;
            if (str_starts_with($name, 'METRIC_')) {
                self::assertStringStartsWith('zitadel.auth.', $value);
                $metrics[] = $value;
            }
        }
        self::assertCount(7, $metrics);
        // Every span and metric has its own name.
        self::assertSame($values, array_values(array_unique($values)));
    }
}
