<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Grant;

use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Grant\ZitadelTokenSet;

final class ZitadelTokenSetTest extends TestCase
{
    public function testRoundTripsTheStoredForm(): void
    {
        $data = ['access_token' => 'a', 'expires_at' => 5, 'refresh_token' => 'r', 'id_token' => 'i', 'scopes' => ['s']];

        self::assertSame($data, ZitadelTokenSet::fromArray($data)?->toArray());
        self::assertNull(ZitadelTokenSet::fromArray([]));
    }
}
