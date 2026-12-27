<?php

declare(strict_types=1);

use Zitadel\Auth\Symfony\Spec\Browser;
use Zitadel\Auth\Symfony\Spec\SpecWebhook;

function zitadelWebhooks(): Browser
{
    return Browser::start(['webhook' => ['signing_key' => 'spec-key']], ['spec.webhook' => SpecWebhook::class]);
}

/** @return array<string, string> */
function zitadelSigned(string $body): array
{
    $time = time();

    return ['HTTP_ZITADEL_SIGNATURE' => 't=' . $time . ',v1=' . hash_hmac('sha256', $time . '.' . $body, 'spec-key')];
}

it('accepts a webhook call once', function (): void {
    $body = json_encode(['id' => bin2hex(random_bytes(8))], JSON_THROW_ON_ERROR);
    $signed = zitadelSigned($body);

    $first = zitadelWebhooks()->send('POST', '/webhook', $signed, content: $body);
    $second = zitadelWebhooks()->send('POST', '/webhook', $signed, content: $body);

    expect($first->getStatusCode())->toBe(200)->and($second->getStatusCode())->toBe(401);
});

it('refuses a webhook call that is not signed', function (): void {
    $response = zitadelWebhooks()->send('POST', '/webhook', content: '{}');

    expect($response->getStatusCode())->toBe(401);
});
