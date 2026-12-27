<?php

declare(strict_types=1);

use Zitadel\Auth\Symfony\Spec\Browser;
use Zitadel\Auth\Symfony\Spec\SpecMcp;

function zitadelMcp(): Browser
{
    return Browser::start(services: ['spec.mcp' => SpecMcp::class]);
}

it('refuses an MCP call without a token and names the metadata', function (): void {
    $browser = zitadelMcp();

    $response = SpecMcp::call($browser, 'tools/call', ['name' => 'whoami']);

    expect($response->getStatusCode())->toBe(401)
        ->and($response->headers->get('WWW-Authenticate'))->toContain('resource_metadata=');
});

it('refuses an MCP call with a broken token', function (): void {
    $browser = zitadelMcp();

    $response = SpecMcp::call($browser, 'tools/call', ['name' => 'whoami'], 'broken');

    expect($response->getStatusCode())->toBe(401);
});

it('serves an MCP call with the access token of a user', function (): void {
    $browser = zitadelMcp();
    $token = $browser->accessToken();

    $response = SpecMcp::call($browser, 'initialize', [
        'protocolVersion' => '2025-06-18',
        'capabilities' => new stdClass(),
        'clientInfo' => ['name' => 'spec', 'version' => '1'],
    ], $token);

    expect($response->getStatusCode())->toBe(200);
});

it('publishes the metadata of the MCP server', function (): void {
    $browser = zitadelMcp();

    $response = $browser->get('/.well-known/oauth-protected-resource/mcp');

    expect($response->getStatusCode())->toBe(200)->and($response->getContent())->toContain('"resource":"http://localhost/mcp"');
});

it('refuses a browser page of another origin', function (): void {
    $browser = zitadelMcp();

    $response = SpecMcp::call($browser, 'tools/call', ['name' => 'whoami'], origin: 'https://evil.example.com');

    expect($response->getStatusCode())->toBe(403);
});

it('lets a configured origin reach the server', function (): void {
    $browser = Browser::start(['mcp' => ['origins' => ['https://app.example.com']]], ['spec.mcp' => SpecMcp::class]);

    $response = SpecMcp::call($browser, 'tools/call', ['name' => 'whoami'], origin: 'https://app.example.com');

    expect($response->getStatusCode())->toBe(401);
});
