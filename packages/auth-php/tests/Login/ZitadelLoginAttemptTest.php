<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Login;

use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Authorize\ZitadelAssurance;
use Zitadel\Auth\Login\ZitadelLoginAttempt;

final class ZitadelLoginAttemptTest extends TestCase
{
    public function testRoundTripsTheSealedForm(): void
    {
        $attempt = new ZitadelLoginAttempt('s', 'n', 'v', '/r', 5, new ZitadelAssurance(mfa: true, maxAge: new \DateInterval('PT3S')));

        self::assertEquals($attempt, ZitadelLoginAttempt::fromArray($attempt->toArray()));
        self::assertNull(ZitadelLoginAttempt::fromArray(['state' => 's']));
        self::assertStringNotContainsString("'v'", var_export($attempt->__debugInfo(), true));
    }
}
