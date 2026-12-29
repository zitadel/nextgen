<?php

declare(strict_types=1);

use Nyholm\Psr7\Response;
use Psr\Http\Message\ResponseInterface;
use Psr\Http\Message\ServerRequestInterface;
use Psr\Http\Server\RequestHandlerInterface;
use Zitadel\Auth\Credential\ZitadelSecret;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Failure\ZitadelServerRefusedException;
use Zitadel\Auth\Identifier\ZitadelScope;
use Zitadel\Auth\Jose\ZitadelKeyFileSigner;
use Zitadel\Auth\Spec\MockServer;
use Zitadel\Auth\Spec\SpecFixture;

/** @param array<string, string> $fields */
function zitadelKeyFile(array $fields): ZitadelSecret
{
    return new ZitadelSecret(json_encode(['keyId' => 'k1', 'key' => MockServer::clientKey(), ...$fields], JSON_THROW_ON_ERROR));
}

it('gets a token with a signed assertion', function (): void {
    $app = SpecFixture::start();
    $signer = new ZitadelKeyFileSigner(zitadelKeyFile(['type' => 'serviceaccount', 'userId' => 'robot']));

    $token = $app->auth->tokens->assertion($signer->subject(), $signer, [new ZitadelScope('openid')])->token();

    expect($token->reveal())->toStartWith('eyJ')
        ->and($app->lastForm('/token')['grant_type'])->toBe('urn:ietf:params:oauth:grant-type:jwt-bearer');
});

it('signs a new assertion for the server as audience', function (): void {
    $app = SpecFixture::start();
    $signer = new ZitadelKeyFileSigner(zitadelKeyFile(['type' => 'serviceaccount', 'userId' => 'robot']));

    $app->auth->tokens->assertion($signer->subject(), $signer, [new ZitadelScope('openid')])->token();
    $assertion = $app->lastForm('/token')['assertion'] ?? null;
    $claims = json_decode((string) base64_decode(strtr(explode('.', is_string($assertion) ? $assertion : '.')[1], '-_', '+/'), true), true);

    expect($claims)->toMatchArray(['iss' => 'robot', 'sub' => 'robot', 'aud' => $app->server . '/zitadel']);
});

it('reads the key file of an application', function (): void {
    $signer = new ZitadelKeyFileSigner(zitadelKeyFile(['type' => 'application', 'appId' => 'a1', 'clientId' => 'web']));

    expect($signer->subject())->toBe('web');
});

it('refuses a file that is not a key', function (): void {
    expect(SpecFixture::watch(fn() => new ZitadelKeyFileSigner(new ZitadelSecret('not json'))))->toThrow(ZitadelConfigInvalidException::class);
});

it('passes on the refusal of the server', function (): void {
    $app = SpecFixture::start();
    $key = openssl_pkey_new(['private_key_type' => OPENSSL_KEYTYPE_RSA, 'private_key_bits' => 2048]);
    $pem = '';
    if ($key === false || !openssl_pkey_export($key, $pem) || !is_string($pem)) {
        throw new RuntimeException('No key could be made.');
    }
    $signer = new ZitadelKeyFileSigner(zitadelKeyFile(['type' => 'serviceaccount', 'userId' => 'robot', 'key' => $pem]));

    $app->router->paths['/zitadel/token'] = new readonly class implements RequestHandlerInterface {
        public function handle(ServerRequestInterface $request): ResponseInterface
        {
            return new Response(400, ['Content-Type' => 'application/json'], '{"error":"invalid_grant"}');
        }
    };

    $error = null;
    try {
        $app->auth->tokens->assertion($signer->subject(), $signer, [new ZitadelScope('openid')])->token();
    } catch (ZitadelServerRefusedException $exception) {
        $error = $exception->serverError;
    }

    expect($error)->toBe('invalid_grant');
});
