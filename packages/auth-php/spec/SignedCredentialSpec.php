<?php

declare(strict_types=1);

use Zitadel\Auth\Credential\ZitadelSignedCredential;
use Zitadel\Auth\Failure\ZitadelServerRefusedException;
use Zitadel\Auth\Identifier\ZitadelKeyId;
use Zitadel\Auth\Jose\ZitadelPemSigner;
use Zitadel\Auth\Spec\MockServer;
use Zitadel\Auth\Spec\SpecFixture;

function zitadelSigned(string $pem, string $issuer = 'zitadel'): SpecFixture
{
    return SpecFixture::start(
        $issuer,
        options: static fn(): array => [
            'credential' => new ZitadelSignedCredential(ZitadelPemSigner::fromPem($pem, 'RS256', new ZitadelKeyId('spec-key'))),
        ],
        clientSecret: null,
        clientId: 'signed-client',
    );
}

it('proves the application with a signed key', function (): void {
    $app = zitadelSigned(MockServer::clientKey());

    $token = $app->auth->serviceTokens()->token();

    expect($token->reveal())->toStartWith('eyJ')->and($app->lastForm('/token'))->not->toHaveKey('client_secret');
});

it('logs a user in with a signed key', function (): void {
    $app = zitadelSigned(MockServer::clientKey(), 'plain');

    $response = $app->visit('/orders');

    expect($response->getStatusCode())->toBe(200);
});

it('is refused with a key that the server does not know', function (): void {
    $app = zitadelSigned(MockServer::unknownKey());

    expect(SpecFixture::watch(fn() => $app->auth->serviceTokens()->token()))->toThrow(ZitadelServerRefusedException::class);
});
