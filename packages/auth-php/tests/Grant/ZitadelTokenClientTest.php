<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Grant;

use Zitadel\Auth\Failure\ZitadelServerRefusedException;
use Zitadel\Auth\Grant\ZitadelServiceGrant;
use Zitadel\Auth\Tests\AuthTestCase;

final class ZitadelTokenClientTest extends AuthTestCase
{
    public function testSendsTheCredentialAndReadsTheTokens(): void
    {
        $this->issuer->answer('/token', ['access_token' => 'a', 'token_type' => 'bearer', 'expires_in' => 60, 'scope' => 'x y']);
        $set = $this->auth()->tokenClient->send(new ZitadelServiceGrant());
        $request = array_last($this->issuer->requests);

        self::assertSame('a', $set->accessToken->reveal());
        self::assertSame($this->clock->now()->getTimestamp() + 60, $set->expiresAt);
        self::assertCount(2, $set->scopes);
        self::assertSame('Basic ' . base64_encode('app:client-secret'), $request?->getHeaderLine('Authorization'));
    }

    public function testKeepsTheErrorOfTheServerOutOfTheMessage(): void
    {
        $this->issuer->answer('/token', ['error' => 'invalid_scope', 'error_description' => 'private detail'], 400);
        try {
            $this->auth()->tokenClient->send(new ZitadelServiceGrant());
            self::fail('The refusal was ignored.');
        } catch (ZitadelServerRefusedException $e) {
            self::assertSame('invalid_scope', $e->serverError);
            self::assertStringNotContainsString('private detail', $e->getMessage());
        }
    }

    public function testNamesARefusedCredential(): void
    {
        $this->issuer->answer('/token', ['error' => 'invalid_client'], 401);
        $this->expectException(ZitadelServerRefusedException::class);

        $this->auth()->tokenClient->send(new ZitadelServiceGrant());
    }

    public function testRefusesATokenOfAnotherType(): void
    {
        $this->issuer->answer('/token', ['access_token' => 'a', 'token_type' => 'DPoP']);
        $this->expectException(ZitadelServerRefusedException::class);

        $this->auth()->tokenClient->send(new ZitadelServiceGrant());
    }
}
