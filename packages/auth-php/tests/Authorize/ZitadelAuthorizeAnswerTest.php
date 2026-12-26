<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Authorize;

use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Authorize\ZitadelAuthorizeAnswer;
use Zitadel\Auth\Identifier\ZitadelIssuer;

final class ZitadelAuthorizeAnswerTest extends TestCase
{
    public function testReadsOnlyTextParameters(): void
    {
        $answer = new ZitadelAuthorizeAnswer(['a' => 'b', 'l' => ['x']], 's', new ZitadelIssuer('https://a.test'));

        self::assertSame('b', $answer->parameter('a'));
        self::assertNull($answer->parameter('l'));
    }
}
