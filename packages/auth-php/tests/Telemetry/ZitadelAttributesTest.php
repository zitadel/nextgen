<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Telemetry;

use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Telemetry\ZitadelAttributes;

final class ZitadelAttributesTest extends TestCase
{
    public function testNamesEverySpanAndMetricOnce(): void
    {
        $values = array_values(array_filter(new \ReflectionClass(ZitadelAttributes::class)->getConstants(), is_string(...)));

        self::assertSame($values, array_values(array_unique($values)));
    }
}
