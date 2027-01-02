<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Internal;

use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Credential\ZitadelSecret;

final class RedactsValueTest extends TestCase
{
    public function testRedactsEveryPrintingPath(): void
    {
        $secret = new ZitadelSecret('hunter2');
        ob_start();
        var_dump($secret);
        print_r($secret);
        var_export($secret);
        $dumped = (string) ob_get_clean();

        self::assertStringNotContainsString('hunter2', $dumped);
        self::assertStringNotContainsString('hunter2', print_r((array) $secret, true));
        self::assertSame('[redacted]', (string) $secret);
        self::assertSame('"[redacted]"', json_encode($secret));
        self::assertSame('hunter2', $secret->reveal());
    }

    public function testCannotBeSerialized(): void
    {
        $this->expectException(\LogicException::class);

        serialize(new ZitadelSecret('hunter2'));
    }
}
