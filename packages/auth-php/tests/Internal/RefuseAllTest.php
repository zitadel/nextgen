<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Internal;

use Nyholm\Psr7\ServerRequest;
use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Internal\RefuseAll;

final class RefuseAllTest extends TestCase
{
    public function testRefusesEverything(): void
    {
        self::assertSame(403, new RefuseAll()->decide(new ServerRequest('GET', '/'))->status);
    }
}
