<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Resource;

use Zitadel\Auth\Resource\ZitadelLocalVerifier;
use Zitadel\Auth\Resource\ZitadelRemoteVerifier;
use Zitadel\Auth\Tests\AuthTestCase;

final class ZitadelVerifiersTest extends AuthTestCase
{
    public function testBuildsBothKinds(): void
    {
        $verifiers = $this->auth()->verifiers;

        self::assertInstanceOf(ZitadelLocalVerifier::class, $verifiers->local());
        self::assertInstanceOf(ZitadelRemoteVerifier::class, $verifiers->remote());
    }
}
