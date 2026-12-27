<?php

declare(strict_types=1);

use Nyholm\Psr7\Request;
use Symfony\Component\HttpFoundation\Response;
use Zitadel\Auth\Credential\ZitadelAccessToken;
use Zitadel\Auth\Proof\ZitadelHttpSignatureSender;
use Zitadel\Auth\Symfony\Spec\Browser;
use Zitadel\Auth\Symfony\Spec\SpecSignatures;

function zitadelSignedOrders(): Browser
{
    return Browser::start(
        ['resources' => ['orders' => [
            'url' => 'https://orders.example.com',
            'audiences' => ['test-client'],
            'proofs' => ['spec.signatures'],
        ]]],
        ['spec.signatures' => SpecSignatures::class],
    );
}

/** @return array<string, string> the headers of a signed POST, as Symfony reads them */
function zitadelSignature(string $address, string $body, string $token): array
{
    $signed = new ZitadelHttpSignatureSender(SpecSignatures::signer(), 'agent')
        ->prove(new Request('POST', $address, [], $body), new ZitadelAccessToken($token));
    $server = ['CONTENT_TYPE' => 'application/json'];
    foreach (['Authorization', 'Content-Digest', 'Signature-Input', 'Signature'] as $name) {
        $server['HTTP_' . strtoupper(str_replace('-', '_', $name))] = $signed->getHeaderLine($name);
    }

    return $server;
}

/** @param array<string, string> $server */
function zitadelPost(Browser $browser, array $server, string $body): Response
{
    return $browser->send('POST', 'http://localhost/api/orders?b=2&a=1', $server, content: $body);
}

it('accepts a signed request once', function (): void {
    $browser = zitadelSignedOrders();
    $signed = zitadelSignature('https://orders.example.com/api/orders?b=2&a=1', '{"a":1}', $browser->accessToken());

    $first = zitadelPost($browser, $signed, '{"a":1}');
    $second = zitadelPost($browser, $signed, '{"a":1}');

    expect($first->getStatusCode())->toBe(200)->and($second->getStatusCode())->toBe(401);
});

it('refuses a signed request whose body was changed', function (): void {
    $browser = zitadelSignedOrders();
    $signed = zitadelSignature('https://orders.example.com/api/orders?b=2&a=1', '{"a":1}', $browser->accessToken());

    $response = zitadelPost($browser, $signed, '{"a":2}');

    expect($response->getStatusCode())->toBe(401);
});
