<?php

declare(strict_types=1);

use GuzzleHttp\Psr7\Request;
use Illuminate\Contracts\Config\Repository;
use Illuminate\Foundation\Application;
use Illuminate\Routing\Router;
use Symfony\Component\HttpFoundation\Response;
use Zitadel\Auth\Credential\ZitadelAccessToken;
use Zitadel\Auth\Laravel\Http\Middleware\ZitadelRequire;
use Zitadel\Auth\Laravel\Spec\SpecFixture;
use Zitadel\Auth\Laravel\Spec\SpecSignatures;
use Zitadel\Auth\Proof\ZitadelHttpSignatureSender;

const ZITADEL_SIGNED = 'http://localhost/signed?b=2&a=1';

function zitadelSignedApi(): SpecFixture
{
    $fixture = SpecFixture::start(bindings: static function (Application $app): void {
        $app->make(Repository::class)->set('zitadel.resources', ['signed' => [
            'url' => SpecFixture::API,
            'audiences' => ['test-client'],
            'proofs' => [SpecSignatures::class],
        ]]);
    });
    $fixture->app->make(Router::class)->post('/signed', static fn(): Response => new Response('ok'))
        ->middleware(ZitadelRequire::api('signed'));

    return $fixture;
}

/** @return array<string, string> the headers of a signed POST, as Laravel reads them */
function zitadelSignature(SpecFixture $fixture, string $body): array
{
    $signed = new ZitadelHttpSignatureSender(SpecSignatures::signer(), 'agent')
        ->prove(new Request('POST', SpecFixture::API . '/signed?b=2&a=1', [], $body), new ZitadelAccessToken($fixture->accessToken()));
    $server = ['CONTENT_TYPE' => 'application/json'];
    foreach (['Authorization', 'Content-Digest', 'Signature-Input', 'Signature'] as $name) {
        $server['HTTP_' . strtoupper(str_replace('-', '_', $name))] = $signed->getHeaderLine($name);
    }

    return $server;
}

it('accepts a signed request once', function (): void {
    $fixture = zitadelSignedApi();
    $signed = zitadelSignature($fixture, '{"a":1}');

    $first = $fixture->send('POST', ZITADEL_SIGNED, $signed, content: '{"a":1}');
    $second = $fixture->send('POST', ZITADEL_SIGNED, $signed, content: '{"a":1}');

    expect($first->getStatusCode())->toBe(200)->and($second->getStatusCode())->toBe(401);
});

it('refuses a signed request whose body was changed', function (): void {
    $fixture = zitadelSignedApi();
    $signed = zitadelSignature($fixture, '{"a":1}');

    $response = $fixture->send('POST', ZITADEL_SIGNED, $signed, content: '{"a":2}');

    expect($response->getStatusCode())->toBe(401);
});
