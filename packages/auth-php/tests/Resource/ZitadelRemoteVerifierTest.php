<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Resource;

use Zitadel\Auth\Credential\ZitadelAccessToken;
use Zitadel\Auth\Dialect\ZitadelExpectation;
use Zitadel\Auth\Failure\ZitadelTokenInvalidException;
use Zitadel\Auth\Identifier\ZitadelAudience;
use Zitadel\Auth\Tests\AuthTestCase;

final class ZitadelRemoteVerifierTest extends AuthTestCase
{
    public function testAsksEveryTimeByDefaultAndCachesWhenAsked(): void
    {
        $this->issuer->answer('/introspect', ['active' => true, 'aud' => 'api', 'sub' => 'u', 'exp' => $this->clock->now()->getTimestamp() + 60]);
        $auth = $this->auth();
        $want = new ZitadelExpectation($this->issuer->issuer, [new ZitadelAudience('api')]);
        $token = new ZitadelAccessToken('opaque');
        $auth->verifiers->remote()->verify($token, $want);
        $auth->verifiers->remote()->verify($token, $want);
        $sent = count($this->issuer->requests);
        $cached = $auth->verifiers->remote(new \DateInterval('PT30S'));
        $cached->verify($token, $want);
        $cached->verify($token, $want);

        self::assertCount($sent + 1, $this->issuer->requests);
    }

    public function testRefusesAnInactiveOrForeignToken(): void
    {
        $auth = $this->auth();
        $want = new ZitadelExpectation($this->issuer->issuer, [new ZitadelAudience('api')]);
        $refused = 0;
        foreach ([['active' => false], ['active' => true, 'aud' => 'other', 'sub' => 'u']] as $answer) {
            $this->issuer->answer('/introspect', $answer);
            try {
                $auth->verifiers->remote()->verify(new ZitadelAccessToken('t'), $want);
                self::fail('The token was accepted.');
            } catch (ZitadelTokenInvalidException) {
                $refused++;
            }
        }

        self::assertSame(2, $refused);
    }
}
