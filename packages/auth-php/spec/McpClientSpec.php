<?php

declare(strict_types=1);

use Nyholm\Psr7\Response;
use Psr\Http\Client\ClientInterface;
use Psr\Http\Message\RequestInterface;
use Psr\Http\Message\ResponseInterface;
use Psr\Http\Message\ServerRequestInterface;
use Psr\Http\Server\RequestHandlerInterface;
use Zitadel\Auth\Client\ZitadelClientDocument;
use Zitadel\Auth\Client\ZitadelClientInfo;
use Zitadel\Auth\Client\ZitadelMcpClient;
use Zitadel\Auth\Failure\ZitadelCallbackInvalidException;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Failure\ZitadelIssuerNotAllowedException;
use Zitadel\Auth\Failure\ZitadelLoginRequiredException;
use Zitadel\Auth\Failure\ZitadelServerRefusedException;
use Zitadel\Auth\Identifier\ZitadelIssuer;
use Zitadel\Auth\Identifier\ZitadelResourceUrl;
use Zitadel\Auth\Policy\ZitadelPolicy;
use Zitadel\Auth\Spec\SpecFixture;
use Zitadel\Auth\Spec\SpecMcpServer;
use Zitadel\Auth\Spec\SpecParts;

/** @return array{SpecFixture, SpecMcpServer} an application whose users use a remote MCP server */
function zitadelRemoteMcp(): array
{
    $app = SpecFixture::start('mcp', static fn(SpecParts $p): array => [
        'allowedPrivateHosts' => ['127.0.0.1', 'mcp.example.com', 'named.example.com'],
    ]);

    return [$app, new SpecMcpServer($app, ['echo' => null, 'delete' => new ZitadelPolicy(scopes: ['files:delete'])])];
}

/** The address of the login that the client asks for. */
function zitadelLoginAddress(ZitadelMcpClient $client, string $owner = 'ada'): string
{
    try {
        SpecFixture::watch(fn() => $client->connect(new ZitadelResourceUrl(SpecMcpServer::ADDRESS), $owner))();
    } catch (ZitadelLoginRequiredException $exception) {
        return $exception->loginUrl?->toString() ?? '';
    }

    return '';
}

function zitadelConnected(SpecFixture $app, ZitadelMcpClient $client): ClientInterface
{
    $callback = SpecFixture::follow(zitadelLoginAddress($client));
    $client->finish($app->request('GET', $callback), 'ada');

    return $client->connect(new ZitadelResourceUrl(SpecMcpServer::ADDRESS), 'ada');
}

/** Calls a tool through the client of the library. */
function zitadelRemoteTool(ClientInterface $http, SpecMcpServer $server, string $tool): ResponseInterface
{
    return $server->call(
        static fn(RequestInterface $r): ResponseInterface => $http->sendRequest($r),
        'tools/call',
        ['name' => $tool, 'arguments' => new \stdClass()],
    );
}

/** A server that names the given login server. */
function zitadelNames(SpecFixture $app, string $issuer): void
{
    $app->router->hosts['named.example.com'] = new readonly class ($issuer) implements RequestHandlerInterface {
        public function __construct(private string $issuer) {}

        public function handle(ServerRequestInterface $request): ResponseInterface
        {
            return str_starts_with($request->getUri()->getPath(), '/.well-known/')
                ? new Response(200, [], (string) json_encode(
                    ['resource' => 'https://named.example.com/mcp', 'authorization_servers' => [$this->issuer]],
                ))
                : new Response(401);
        }
    };
}

it('refuses a server with a private address', function (): void {
    $app = SpecFixture::start();
    $client = new ZitadelMcpClient($app->auth);

    expect(SpecFixture::watch(fn() => $client->connect(new ZitadelResourceUrl('https://127.0.0.1/mcp'), 'ada')))
        ->toThrow(ZitadelServerRefusedException::class);
});

it('starts a login at the login server that the MCP server names', function (): void {
    [$app] = zitadelRemoteMcp();

    $address = zitadelLoginAddress(new ZitadelMcpClient($app->auth, appClientServers: ['https://mcp.example.com']));

    expect($address)->toStartWith($app->server . '/mcp/authorize?')
        ->toContain('code_challenge_method=S256')->toContain('resource=' . rawurlencode(SpecMcpServer::ADDRESS));
});

it('logs in and reaches a protected server', function (): void {
    [$app, $server] = zitadelRemoteMcp();
    $http = zitadelConnected($app, new ZitadelMcpClient($app->auth, appClientServers: ['https://mcp.example.com']));

    $response = zitadelRemoteTool($http, $server, 'echo');

    expect((string) $response->getBody())->toContain('caller ada');
});

it('asks for a new login with the scope that a tool needs', function (): void {
    [$app, $server] = zitadelRemoteMcp();
    $http = zitadelConnected($app, new ZitadelMcpClient($app->auth, appClientServers: ['https://mcp.example.com']));
    $address = '';

    try {
        SpecFixture::watch(fn() => zitadelRemoteTool($http, $server, 'delete'))();
    } catch (ZitadelLoginRequiredException $exception) {
        $address = rawurldecode($exception->loginUrl?->toString() ?? '');
    }

    expect($address)->toContain('files:delete');
});

it('keeps the token away from other servers', function (): void {
    [$app] = zitadelRemoteMcp();
    $http = zitadelConnected($app, new ZitadelMcpClient($app->auth, appClientServers: ['https://mcp.example.com']));
    zitadelNames($app, $app->server . '/mcp');

    expect(SpecFixture::watch(fn() => $http->sendRequest(new \Nyholm\Psr7\Request('GET', 'https://named.example.com/other'))))
        ->toThrow(ZitadelConfigInvalidException::class)
        ->and(array_filter($app->transport->requests, static fn($r): bool => $r->getUri()->getPath() === '/other'))->toBe([]);
});

it('finishes a login only for the user who started it', function (): void {
    [$app] = zitadelRemoteMcp();
    $client = new ZitadelMcpClient($app->auth, appClientServers: ['https://mcp.example.com']);
    $callback = SpecFixture::follow(zitadelLoginAddress($client));

    expect(SpecFixture::watch(fn() => $client->finish($app->request('GET', $callback), 'eve')))->toThrow(ZitadelCallbackInvalidException::class);
});

it('gets a token without a user', function (): void {
    [$app, $server] = zitadelRemoteMcp();
    $http = new ZitadelMcpClient($app->auth, appClientServers: ['https://mcp.example.com'])->connectService(new ZitadelResourceUrl(SpecMcpServer::ADDRESS));

    zitadelRemoteTool($http, $server, 'echo');

    expect($app->lastForm('/token')['grant_type'])->toBe('client_credentials');
});

it('refuses one that is not allowed', function (): void {
    [$app] = zitadelRemoteMcp();
    $client = new ZitadelMcpClient($app->auth, allowedIssuers: [new ZitadelIssuer('https://auth.example.com')], appClientServers: ['https://mcp.example.com']);

    expect(SpecFixture::watch(fn() => zitadelLoginAddress($client)))->toThrow(ZitadelIssuerNotAllowedException::class);
});

it('refuses a login server on a private address', function (): void {
    [$app] = zitadelRemoteMcp();
    zitadelNames($app, 'https://10.0.0.1');

    expect(SpecFixture::watch(fn() => new ZitadelMcpClient($app->auth, appClientServers: ['https://mcp.example.com'])->connect(new ZitadelResourceUrl('https://named.example.com/mcp'), 'ada')))
        ->toThrow(ZitadelServerRefusedException::class)->and($app->calls('/.well-known/oauth-authorization-server'))->toBe(0);
});

it('refuses a name that stands for a private address', function (): void {
    [$app] = zitadelRemoteMcp();
    zitadelNames($app, 'https://localhost');
    $client = new ZitadelMcpClient($app->auth, appClientServers: ['https://mcp.example.com']);

    expect(SpecFixture::watch(fn() => $client->connect(new ZitadelResourceUrl('https://named.example.com/mcp'), 'ada')))
        ->toThrow(ZitadelServerRefusedException::class)
        ->and(array_filter($app->transport->requests, static fn($r): bool => $r->getUri()->getHost() === 'localhost'))->toBe([]);
});

it('uses the address of its client document as client ID', function (): void {
    [$app] = zitadelRemoteMcp();
    $document = new ZitadelClientDocument(
        'https://app.example.com/oauth/client.json',
        new ZitadelClientInfo('Example', [SpecFixture::APP . '/auth/callback']),
    );

    $address = zitadelLoginAddress(new ZitadelMcpClient($app->auth, [$document]));

    expect($address)->toContain('client_id=' . rawurlencode('https://app.example.com/oauth/client.json'));
});
