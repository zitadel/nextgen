<?php

declare(strict_types=1);

use Nyholm\Psr7\ServerRequest;
use Psr\Http\Message\ResponseInterface;
use Zitadel\Auth\Client\ZitadelClientDocument;
use Zitadel\Auth\Client\ZitadelClientDocumentHandler;
use Zitadel\Auth\Client\ZitadelClientInfo;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Spec\SpecFixture;

const ZITADEL_DOCUMENT = 'https://app.example.com/oauth/client.json';

function zitadelDocument(string $url = ZITADEL_DOCUMENT, ?\DateInterval $cacheFor = null): ZitadelClientDocument
{
    return new ZitadelClientDocument($url, new ZitadelClientInfo('Example', [SpecFixture::APP . '/auth/callback']), $cacheFor);
}

function zitadelServed(string $method = 'GET'): ResponseInterface
{
    $app = SpecFixture::start();

    return new ZitadelClientDocumentHandler(zitadelDocument(), $app->http)->handle(new ServerRequest($method, ZITADEL_DOCUMENT));
}

it('serves a document whose client ID is its own address', function (): void {
    $response = zitadelServed();

    expect(json_decode((string) $response->getBody(), true))->toMatchArray([
        'client_id' => ZITADEL_DOCUMENT,
        'redirect_uris' => [SpecFixture::APP . '/auth/callback'],
        'token_endpoint_auth_method' => 'none',
    ]);
});

it('lets the document be cached', function (): void {
    $response = zitadelServed();

    expect($response->getHeaderLine('Cache-Control'))->toBe('public, max-age=3600');
});

it('serves the document only for reading', function (): void {
    $response = zitadelServed('POST');

    expect($response->getStatusCode())->toBe(405);
});

it('refuses an address that cannot be a client ID', function (string $url): void {
    expect(SpecFixture::watch(fn() => zitadelDocument($url)))->toThrow(ZitadelConfigInvalidException::class);
})->with(['http://app.example.com/client.json', 'https://app.example.com', 'https://app.example.com/a/../client.json']);

it('refuses a negative time to cache', function (): void {
    $backwards = new \DateInterval('PT1H');
    $backwards->invert = 1;

    expect(SpecFixture::watch(fn() => zitadelDocument(cacheFor: $backwards)))->toThrow(ZitadelConfigInvalidException::class);
});
