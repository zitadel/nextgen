<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Internal;

use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Identifier\ZitadelResourceUrl;
use Zitadel\Auth\Identifier\ZitadelScope;
use Zitadel\Auth\Internal\Grants;

final class GrantsTest extends TestCase
{
    public function testAddsOnlyWhatIsSet(): void
    {
        self::assertSame([], Grants::optional([], null));
        self::assertSame(
            ['scope' => 'a b', 'resource' => 'https://api.test'],
            Grants::optional([new ZitadelScope('a'), new ZitadelScope('b')], new ZitadelResourceUrl('https://api.test')),
        );
    }
}
