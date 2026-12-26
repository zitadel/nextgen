<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Config;

use PHPUnit\Framework\Attributes\DataProvider;
use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Config\ZitadelLifetime;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;

final class ZitadelLifetimeTest extends TestCase
{
    public function testKeepsBothLimits(): void
    {
        $lifetime = new ZitadelLifetime(new \DateInterval('PT1H'), new \DateInterval('P1D'));

        self::assertSame(1, $lifetime->idle->h);
        self::assertSame(1, $lifetime->max->d);
    }

    #[DataProvider('refused')]
    public function testRefusesImpossibleLimits(string $idle, string $max, string $field): void
    {
        try {
            new ZitadelLifetime(new \DateInterval($idle), new \DateInterval($max));
            self::fail('Expected a refusal.');
        } catch (ZitadelConfigInvalidException $error) {
            self::assertSame($field, $error->field);
        }
    }

    /** @return iterable<array{string, string, string}> */
    public static function refused(): iterable
    {
        yield ['PT0S', 'PT1H', 'lifetime.idle'];
        yield ['PT1H', 'PT0S', 'lifetime.max'];
        yield ['P2D', 'P1D', 'lifetime.idle'];
    }
}
