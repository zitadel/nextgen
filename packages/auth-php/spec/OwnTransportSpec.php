<?php

declare(strict_types=1);

use Psr\Http\Message\RequestInterface;
use Zitadel\Auth\AuthZen\ZitadelAuthZenDecider;
use Zitadel\Auth\Client\ZitadelMcpClient;
use Zitadel\Auth\Credential\ZitadelSecret;
use Zitadel\Auth\Failure\ZitadelLoginRequiredException;
use Zitadel\Auth\Identifier\ZitadelResourceUrl;
use Zitadel\Auth\Identifier\ZitadelScope;
use Zitadel\Auth\Jose\ZitadelPemSigner;
use Zitadel\Auth\Logout\ZitadelLogoutStartOptions;
use Zitadel\Auth\Permission\ZitadelAction;
use Zitadel\Auth\Permission\ZitadelObjectRef;
use Zitadel\Auth\Spec\MockServer;
use Zitadel\Auth\Spec\SpecFixture;
use Zitadel\Auth\Spec\SpecMcpServer;
use Zitadel\Auth\ZitadelAuth;
use Zitadel\Auth\ZitadelAuthOptions;

/** An application with a transport that knows only these endpoints of the login server. */
function zitadelStrict(string $issuer = 'zitadel'): SpecFixture
{
    $app = SpecFixture::start($issuer);
    $known = array_map(
        static fn(string $path): string => $app->server . '/' . $issuer . $path,
        ['/.well-known/openid-configuration', '/token', '/jwks', '/introspect', '/revoke', '/access/v1/evaluation'],
    );
    $app->router->allows = static fn(RequestInterface $r): bool => in_array((string) $r->getUri(), $known, true);

    return $app;
}

it('runs a login over the transport of the application', function (): void {
    $app = zitadelStrict();

    $response = $app->visit('/orders');

    expect((string) $response->getBody())->toBe('ada')->and($app->router->refused)->toBe([]);
});

it('runs a renewal over it', function (): void {
    $app = zitadelStrict('short');
    $app->visit('/orders');

    $app->get('/orders');

    expect($app->lastForm('/token')['grant_type'])->toBe('refresh_token')->and($app->router->refused)->toBe([]);
});

it('runs a logout with revocation over it', function (): void {
    $app = zitadelStrict();
    $app->visit('/orders');

    $app->auth->logout->start($app->request('POST', '/auth/logout'), new ZitadelLogoutStartOptions(revokeTokens: true));

    expect($app->calls('/revoke'))->toBeGreaterThan(0)->and($app->router->refused)->toBe([]);
});

it('runs a service token over it', function (): void {
    $app = zitadelStrict();

    $token = $app->auth->serviceTokens()->token();

    expect($token->reveal())->toStartWith('eyJ')->and($app->router->refused)->toBe([]);
});

it('runs a token for one API over it', function (): void {
    $app = zitadelStrict('plain');
    $api = new ZitadelResourceUrl(SpecFixture::API);
    $app->logInFor($api);

    $session = $app->auth->tokens->accessTokenFor($app->session(), $api);

    expect($session->accessTokenFor($api)->reveal())->toStartWith('eyJ')->and($app->router->refused)->toBe([]);
});

it('runs a check at the login server over it', function (): void {
    $app = zitadelStrict();

    $principal = $app->auth->verifiers->remote()->verify(
        new \Zitadel\Auth\Credential\ZitadelAccessToken($app->auth->serviceTokens()->token()->reveal()),
        $app->auth->resource(new ZitadelResourceUrl(SpecFixture::API), audiences: [new \Zitadel\Auth\Identifier\ZitadelAudience(SpecFixture::API), new \Zitadel\Auth\Identifier\ZitadelAudience('default')])->expectation(),
    );

    expect($principal->id->value)->toBe('ada')->and($app->router->refused)->toBe([]);
});

it('runs a service account assertion over it', function (): void {
    $app = zitadelStrict();
    $signer = new ZitadelPemSigner(new ZitadelSecret(MockServer::clientKey()), 'RS256');

    $token = $app->auth->tokens->assertion('robot', $signer, [new ZitadelScope('openid')])->token();

    expect($token->reveal())->toStartWith('eyJ')->and($app->router->refused)->toBe([]);
});

it('runs a permission decision over it', function (): void {
    $app = zitadelStrict();
    $app->visit('/orders');
    $decider = new ZitadelAuthZenDecider($app->auth, $app->server . '/zitadel');
    $auth = new ZitadelAuth($app->auth->config, $app->http, $app->cache, new ZitadelAuthOptions(clock: $app->clock, decider: $decider));

    $answer = $auth->decide($app->session()->principal($auth->options->dialect), new ZitadelAction('read'), object: new ZitadelObjectRef('document', '42'));

    expect($answer->allowed)->toBeTrue()->and($app->router->refused)->toBe([]);
});

it('runs a back-channel logout over it', function (): void {
    $app = SpecFixture::stored('logout');
    $app->router->allows = static fn(RequestInterface $r): bool => str_starts_with((string) $r->getUri(), $app->server . '/logout/');
    $app->visit('/orders');

    $response = $app->send('POST', '/auth/backchannel-logout', form: ['logout_token' => $app->token(['scope' => 'logout'])]);

    expect($response->getStatusCode())->toBe(200)->and($app->router->refused)->toBe([]);
});

it('runs a login at a remote MCP server over it', function (): void {
    $app = SpecFixture::start('mcp', static fn(): array => ['allowedPrivateHosts' => ['127.0.0.1', 'mcp.example.com']]);
    $server = new SpecMcpServer($app, ['echo' => null]);
    $app->router->allows = static fn(RequestInterface $r): bool => $r->getUri()->getHost() === 'mcp.example.com'
        || str_starts_with((string) $r->getUri(), $app->server . '/');
    $client = new ZitadelMcpClient($app->auth, appClientServers: ['https://mcp.example.com']);
    $api = new ZitadelResourceUrl(SpecMcpServer::ADDRESS);
    try {
        $client->connect($api, 'ada');
    } catch (ZitadelLoginRequiredException $exception) {
        $client->finish($app->request('GET', SpecFixture::follow($exception->loginUrl?->toString() ?? '')), 'ada');
    }
    $http = $client->connect($api, 'ada');

    $response = $server->call(static fn(RequestInterface $r) => $http->sendRequest($r), 'tools/call', ['name' => 'echo']);

    expect((string) $response->getBody())->toContain('caller ada')->and($app->router->refused)->toBe([]);
});

it('fails a call that the transport does not know', function (): void {
    $app = zitadelStrict();
    $app->router->allows = static fn(): bool => false;

    expect(SpecFixture::watch(fn() => $app->auth->ready()))->toThrow(\Zitadel\Auth\Failure\ZitadelServerUnavailableException::class);
});
