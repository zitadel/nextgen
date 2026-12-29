<?php

declare(strict_types=1);

use Nyholm\Psr7\ServerRequest;
use Psr\Http\Message\RequestInterface;
use Psr\Http\Message\ResponseInterface;
use Zitadel\Auth\Policy\ZitadelPolicy;
use Zitadel\Auth\Spec\SpecFixture;
use Zitadel\Auth\Spec\SpecMcpServer;
use Zitadel\Auth\Spec\SpecRouter;

/** @return array{SpecFixture, SpecMcpServer} */
function zitadelMcp(string $issuer = 'mcp'): array
{
    $app = SpecFixture::start($issuer);

    return [$app, new SpecMcpServer($app, [
        'echo' => null,
        'delete' => new ZitadelPolicy(scopes: ['files:delete']),
        'admin' => new ZitadelPolicy(roles: ['owner']),
    ])];
}

/** Calls a tool with a token, or without one. */
function zitadelTool(SpecFixture $app, SpecMcpServer $server, string $tool, ?string $token): ResponseInterface
{
    return $server->call(
        static fn(RequestInterface $r): ResponseInterface => $app->router->sendRequest(
            $token === null ? $r : $r->withHeader('Authorization', 'Bearer ' . $token),
        ),
        'tools/call',
        ['name' => $tool, 'arguments' => new \stdClass()],
    );
}

it('runs a tool for a caller with a token', function (): void {
    [$app, $server] = zitadelMcp();

    $response = zitadelTool($app, $server, 'echo', $app->token());

    expect($response->getStatusCode())->toBe(200)->and((string) $response->getBody())->toContain('caller ada');
});

it('refuses a call without a token and names its login server', function (): void {
    [$app, $server] = zitadelMcp();

    $response = zitadelTool($app, $server, 'echo', null);

    expect($response->getStatusCode())->toBe(401)->and($response->getHeaderLine('WWW-Authenticate'))
        ->toContain('resource_metadata="https://mcp.example.com/.well-known/oauth-protected-resource/mcp"');
});

it('answers an admin that calls %s with %i', function (string $tool, int $status): void {
    [$app, $server] = zitadelMcp();

    $response = zitadelTool($app, $server, $tool, $app->token());

    expect($response->getStatusCode())->toBe($status);
})->with([['echo', 200], ['admin', 403]]);

it('refuses a token that is not one', function (): void {
    [$app, $server] = zitadelMcp();

    $response = zitadelTool($app, $server, 'echo', 'nonsense');

    expect($response->getStatusCode())->toBe(401);
});

it('refuses a token for another server', function (): void {
    [$app, $server] = zitadelMcp('zitadel');

    $response = zitadelTool($app, $server, 'echo', $app->token());

    expect($response->getStatusCode())->toBe(401)->and($server->ran)->toBe([]);
});

it('names the scope that a tool needs', function (): void {
    [$app, $server] = zitadelMcp();

    $response = zitadelTool($app, $server, 'delete', $app->token());

    expect($response->getStatusCode())->toBe(403)->and($response->getHeaderLine('WWW-Authenticate'))
        ->toContain('error="insufficient_scope"')->toContain('files:delete')->and($server->ran)->toBe([]);
});

it('refuses a tool whose role the caller lacks', function (): void {
    [$app, $server] = zitadelMcp();

    $response = zitadelTool($app, $server, 'admin', $app->token());

    expect($response->getStatusCode())->toBe(403)->and($server->ran)->toBe([]);
});

it('refuses a request for another host', function (): void {
    [$app, $server] = zitadelMcp();

    $response = $app->router->sendRequest(new ServerRequest('POST', SpecMcpServer::ADDRESS, ['Host' => 'evil.example.com'], '{}'));

    expect($response->getStatusCode())->toBe(421);
});

it('publishes the login server and the scopes of its tools', function (): void {
    [$app, $server] = zitadelMcp();

    $response = $app->router->sendRequest(SpecRouter::incoming(
        new ServerRequest('GET', 'https://mcp.example.com/.well-known/oauth-protected-resource/mcp'),
    ));

    expect(json_decode((string) $response->getBody(), true))->toMatchArray([
        'resource' => SpecMcpServer::ADDRESS,
        'authorization_servers' => [$app->server . '/mcp'],
        'scopes_supported' => ['files:delete'],
    ]);
});

/** @return array{SpecFixture, SpecMcpServer} an MCP server that asks the decision point about each call */
function zitadelDecidedMcp(): array
{
    $app = SpecFixture::start('mcp');

    return [$app, new SpecMcpServer($app, ['allowed' => null, 'denied' => null], decide: true)];
}

it('runs a tool that the decision point allows', function (): void {
    [$app, $server] = zitadelDecidedMcp();

    zitadelTool($app, $server, 'allowed', $app->token());

    expect($server->ran)->toBe(['allowed']);
});

it('refuses a tool that the decision point denies', function (): void {
    [$app, $server] = zitadelDecidedMcp();

    $response = zitadelTool($app, $server, 'denied', $app->token());

    expect((string) $response->getBody())->toContain('-32001')->and($server->ran)->toBe([]);
});
