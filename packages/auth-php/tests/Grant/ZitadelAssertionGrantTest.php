<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Grant;

use Zitadel\Auth\Grant\ZitadelAssertionGrant;
use Zitadel\Auth\Identifier\ZitadelUserId;
use Zitadel\Auth\Jose\ZitadelJwt;
use Zitadel\Auth\Tests\AuthTestCase;

final class ZitadelAssertionGrantTest extends AuthTestCase
{
    public function testSignsTheAssertionForTheIssuer(): void
    {
        $grant = new ZitadelAssertionGrant($this->issuer->signer, new ZitadelUserId('svc'), $this->issuer->issuer, $this->clock);
        $fields = $grant->parameters();

        self::assertSame('urn:ietf:params:oauth:grant-type:jwt-bearer', $fields['grant_type'] ?? null);
        self::assertSame('svc', ZitadelJwt::parse(is_string($fields['assertion'] ?? null) ? $fields['assertion'] : '')->claims->string('iss'));
    }
}
