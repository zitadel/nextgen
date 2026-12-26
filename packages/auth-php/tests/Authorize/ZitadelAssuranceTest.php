<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Authorize;

use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Authorize\ZitadelAssurance;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;

final class ZitadelAssuranceTest extends TestCase
{
    public function testChecksFactorsClassAndAge(): void
    {
        self::assertTrue(new ZitadelAssurance(mfa: true)->isMet(null, ['mfa'], null, 0));
        self::assertTrue(new ZitadelAssurance(mfa: true)->isMet('mfa', [], null, 0));
        self::assertFalse(new ZitadelAssurance(mfa: true)->isMet('pwd', ['pwd'], null, 0));
        self::assertFalse(new ZitadelAssurance(acr: ['gold'])->isMet('silver', [], null, 0));
        self::assertTrue(new ZitadelAssurance(maxAge: new \DateInterval('PT100S'))->isMet(null, [], 900, 1000));
        self::assertFalse(new ZitadelAssurance(maxAge: new \DateInterval('PT100S'))->isMet(null, [], 800, 1000));
        self::assertFalse(new ZitadelAssurance(maxAge: new \DateInterval('PT100S'))->isMet(null, [], null, 1000));
    }

    public function testRefusesAZeroAge(): void
    {
        $this->expectException(ZitadelConfigInvalidException::class);

        new ZitadelAssurance(maxAge: new \DateInterval('PT0S'));
    }
}
