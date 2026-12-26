<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Credential;

use Zitadel\Auth\Credential\ZitadelSignedCredential;
use Zitadel\Auth\Credential\ZitadelTokenRequest;
use Zitadel\Auth\Identifier\ZitadelClientId;
use Zitadel\Auth\Jose\ZitadelJwt;
use Zitadel\Auth\Tests\AuthTestCase;

final class ZitadelSignedCredentialTest extends AuthTestCase
{
    public function testSendsAShortLivedAssertion(): void
    {
        $credential = new ZitadelSignedCredential($this->issuer->signer, new ZitadelClientId('app'), $this->issuer->issuer, $this->clock);
        $request = $credential->authenticate(new ZitadelTokenRequest(new \Uri\Rfc3986\Uri('https://a.test/token')));
        $claims = ZitadelJwt::parse(\Zitadel\Auth\Internal\Json::strings([$request->parameters['client_assertion'] ?? ''])[0] ?? '')->claims;

        self::assertSame('app', $claims->string('sub'));
        self::assertSame($this->issuer->issuer->value, $claims->string('aud'));
        self::assertSame($this->clock->now()->getTimestamp() + 60, $claims->time('exp'));
    }
}
