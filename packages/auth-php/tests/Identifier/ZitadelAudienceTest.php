<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Identifier;

use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Identifier\ZitadelAudience;
use Zitadel\Auth\Identifier\ZitadelResourceUrl;

final class ZitadelAudienceTest extends TestCase
{
    public function testKeepsItsText(): void
    {
        self::assertSame('abc-1', (string) new ZitadelAudience('abc-1'));
        self::assertSame('abc-1', new ZitadelAudience('abc-1')->value);
    }

    public function testRefusesAnEmptyValue(): void
    {
        $this->expectException(ZitadelConfigInvalidException::class);

        new ZitadelAudience('');
    }

    public function testTakesTheExactTextOfAResourceAddress(): void
    {
        $resource = new ZitadelResourceUrl('https://API.example.com/x/');

        self::assertSame('https://API.example.com/x/', ZitadelAudience::fromResourceUrl($resource)->value);
    }
}
