<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Grant;

use PHPUnit\Framework\Attributes\DataProvider;
use Zitadel\Auth\Credential\ZitadelRefreshToken;
use Zitadel\Auth\Credential\ZitadelSealer;
use Zitadel\Auth\Credential\ZitadelSecret;
use Zitadel\Auth\Failure\ZitadelAuthException;
use Zitadel\Auth\Failure\ZitadelRenewalRefusedException;
use Zitadel\Auth\Grant\ZitadelRefreshGrant;
use Zitadel\Auth\Grant\ZitadelTokenRenewer;
use Zitadel\Auth\Internal\Json;
use Zitadel\Auth\Tests\AuthTestCase;
use Zitadel\Auth\Tests\Vectors;

final class ZitadelTokenRenewerTest extends AuthTestCase
{
    public function testRenewsOnceForTheSameOldToken(): void
    {
        $this->issuer->answer('/token', ['access_token' => 'a2', 'refresh_token' => 'r2', 'token_type' => 'Bearer']);
        $renewer = $this->renewer();
        $first = $renewer->renew(new ZitadelRefreshGrant(new ZitadelRefreshToken('r1')));
        $sent = count($this->issuer->requests);
        $second = $renewer->renew(new ZitadelRefreshGrant(new ZitadelRefreshToken('r1')));

        self::assertSame($first->toArray(), $second->toArray());
        self::assertCount($sent, $this->issuer->requests);
    }

    public function testReportsAUsedRefreshToken(): void
    {
        $this->issuer->answer('/token', ['error' => 'invalid_request'], 400);
        $this->expectException(ZitadelRenewalRefusedException::class);

        $this->renewer()->renew(new ZitadelRefreshGrant(new ZitadelRefreshToken('used')));
    }

    private function renewer(): ZitadelTokenRenewer
    {
        $auth = $this->auth();

        return new ZitadelTokenRenewer($auth->tokenClient, new ZitadelSealer([new ZitadelSecret(str_repeat('k', 32))]), $auth->services);
    }

    /** @return iterable<string, array{array<string, mixed>}> */
    public static function shared(): iterable
    {
        return Vectors::cases('refresh');
    }

    /** @param array<string, mixed> $case */
    #[DataProvider('shared')]
    public function testAnswersAsTheSharedVectors(array $case): void
    {
        $auth = $this->auth();
        $session = $this->logIn($auth)->session;
        $this->issuer->answer('/token', Json::map($case['body']) ?? [], Vectors::number($case['status']));
        $renewer = new ZitadelTokenRenewer($auth->tokenClient, new ZitadelSealer($this->config()->secrets), $auth->services);
        $error = null;
        try {
            $set = $renewer->renew(new ZitadelRefreshGrant($session->tokens->refreshToken ?? new ZitadelRefreshToken('r1')));
            self::assertSame('new', $set->accessToken->reveal());
        } catch (ZitadelAuthException $e) {
            $error = $e->errorCode->value;
        }

        self::assertSame($case['error'], $error);
    }
}
