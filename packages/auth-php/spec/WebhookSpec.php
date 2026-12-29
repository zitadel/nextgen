<?php

declare(strict_types=1);

use Zitadel\Auth\Credential\ZitadelSecret;
use Zitadel\Auth\Failure\ZitadelWebhookInvalidException;
use Zitadel\Auth\Port\ZitadelMemoryCache;
use Zitadel\Auth\Spec\SpecFixture;
use Zitadel\Auth\Webhook\ZitadelWebhookVerifier;

const ZITADEL_WEBHOOK_KEY = 'webhook-signing-key';

/** Runs the verifier of an application on a call that was signed at the given time. */
function zitadelWebhook(SpecFixture $app, string $body, int $time, ?string $sent = null): string
{
    $signature = 't=' . $time . ',v1=' . hash_hmac('sha256', $time . '.' . $body, ZITADEL_WEBHOOK_KEY);
    $verifier = new ZitadelWebhookVerifier(new ZitadelSecret(ZITADEL_WEBHOOK_KEY), $app->clock, $app->cache);

    return $verifier->verify($app->request('POST', '/webhooks', ['ZITADEL-Signature' => $signature], body: $sent ?? $body));
}

it('accepts a call that ZITADEL signed', function (): void {
    $app = SpecFixture::start();

    $body = zitadelWebhook($app, '{"event":"user.created"}', $app->clock->now()->getTimestamp());

    expect($body)->toBe('{"event":"user.created"}');
});

it('refuses a body that was changed', function (): void {
    $app = SpecFixture::start();

    expect(SpecFixture::watch(fn() => zitadelWebhook($app, '{"a":1}', $app->clock->now()->getTimestamp(), '{"a":2}')))
        ->toThrow(ZitadelWebhookInvalidException::class);
});

it('refuses an old call', function (): void {
    $app = SpecFixture::start();

    expect(SpecFixture::watch(fn() => zitadelWebhook($app, '{"a":1}', $app->clock->now()->getTimestamp() - 301)))
        ->toThrow(ZitadelWebhookInvalidException::class);
});

it('accepts a signed call once', function (): void {
    $app = SpecFixture::start();
    $time = $app->clock->now()->getTimestamp();
    zitadelWebhook($app, '{"a":1}', $time);

    expect(SpecFixture::watch(fn() => zitadelWebhook($app, '{"a":1}', $time)))->toThrow(ZitadelWebhookInvalidException::class);
});

it('refuses a call without a signature', function (): void {
    $app = SpecFixture::start();
    $verifier = new ZitadelWebhookVerifier(new ZitadelSecret(ZITADEL_WEBHOOK_KEY), $app->clock, new ZitadelMemoryCache());

    expect(SpecFixture::watch(fn() => $verifier->verify($app->request('POST', '/webhooks', body: '{}'))))->toThrow(ZitadelWebhookInvalidException::class);
});
