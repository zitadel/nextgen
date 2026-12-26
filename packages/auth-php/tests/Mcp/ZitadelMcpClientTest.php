<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Mcp;

use Nyholm\Psr7\Response;
use Psr\Http\Message\RequestInterface;
use Psr\Http\Message\ResponseInterface;
use Zitadel\Auth\Failure\ZitadelCallbackInvalidException;
use Zitadel\Auth\Failure\ZitadelLoginRequiredException;
use Zitadel\Auth\Failure\ZitadelPermissionMissingException;
use Zitadel\Auth\Failure\ZitadelServerRefusedException;
use Zitadel\Auth\Identifier\ZitadelResourceUrl;
use Zitadel\Auth\Mcp\ZitadelMcpClient;
use Zitadel\Auth\Port\ZitadelHttp;
use Zitadel\Auth\Testkit\ZitadelScriptedTransport;
use Zitadel\Auth\Tests\AuthTestCase;
use Zitadel\Auth\ZitadelAuth;
use Zitadel\Auth\ZitadelAuthOptions;

final class ZitadelMcpClientTest extends AuthTestCase
{
    private const string SERVER = 'https://mcp.test/mcp';

    private ZitadelScriptedTransport $transport;

    private int $issued = 0;

    /** @var list<array{int, string}> the next answers of the MCP server: status and challenge */
    private array $challenges = [];

    public function testLogsInAndAddsTheTokenForThisServerOnly(): void
    {
        $client = $this->client();
        $server = new ZitadelResourceUrl(self::SERVER);
        try {
            $client->connect($server, 'owner');
            self::fail('A login was not asked for.');
        } catch (ZitadelLoginRequiredException $e) {
            parse_str((string) $e->loginUrl?->getRawQuery(), $query);
        }
        self::assertSame(self::SERVER, $query['resource'] ?? null);
        self::assertSame('S256', $query['code_challenge_method'] ?? null);
        self::assertIsString($query['state'] ?? null);

        $callback = $this->request(query: ['code' => 'c', 'state' => $query['state']]);
        $client->finish($callback, 'owner');
        $connected = $client->connect($server, 'owner');
        $connected->sendRequest(new \Nyholm\Psr7\Request('POST', self::SERVER));
        self::assertSame('Bearer a1', $this->lastRequest()->getHeaderLine('Authorization'));
        $connected->sendRequest(new \Nyholm\Psr7\Request('POST', 'https://evil.test/mcp'));
        self::assertSame('', $this->lastRequest()->getHeaderLine('Authorization'));

        $this->expectException(ZitadelCallbackInvalidException::class);
        $client->finish($callback, 'owner');
    }

    public function testRefusesAMetadataDocumentOfAnotherServer(): void
    {
        $this->expectException(ZitadelServerRefusedException::class);

        $this->client(resource: 'https://evil.test/mcp')->connect(new ZitadelResourceUrl(self::SERVER), 'owner');
    }

    private function lastRequest(): RequestInterface
    {
        return array_last($this->transport->requests) ?? self::fail('No request was sent.');
    }

    private function client(string $resource = self::SERVER, int $stepUps = 2): ZitadelMcpClient
    {
        $this->transport = new ZitadelScriptedTransport(function (RequestInterface $request) use ($resource): ResponseInterface {
            $json = static fn(array $body): Response => new Response(200, [], (string) json_encode($body));

            return match ((string) $request->getUri()) {
                'https://mcp.test/.well-known/oauth-protected-resource/mcp' => $json(['resource' => $resource, 'authorization_servers' => ['https://login.test']]),
                'https://login.test/.well-known/oauth-authorization-server' => $json([
                    'issuer' => 'https://login.test',
                    'authorization_endpoint' => 'https://login.test/authorize',
                    'token_endpoint' => 'https://login.test/token',
                    'code_challenge_methods_supported' => ['S256'],
                ]),
                'https://login.test/.well-known/openid-configuration' => new Response(404),
                'https://login.test/token' => $json(['access_token' => 'a' . ++$this->issued, 'refresh_token' => 'r', 'token_type' => 'Bearer', 'expires_in' => 300]),
                default => $this->api($request),
            };
        });
        $auth = new ZitadelAuth(
            $this->config(),
            ZitadelHttp::from($this->transport, $this->factory),
            $this->cache,
            // The test names do not resolve, so they count as private hosts that are allowed.
            new ZitadelAuthOptions(clock: $this->clock, allowedPrivateHosts: ['mcp.test', 'login.test']),
        );
        $registration = new \Zitadel\Auth\Mcp\ZitadelFixedRegistration(
            new \Zitadel\Auth\Identifier\ZitadelIssuer('https://login.test'),
            new \Zitadel\Auth\Identifier\ZitadelClientId('c'),
        );

        return new ZitadelMcpClient($auth, [$registration], maxStepUps: $stepUps);
    }

    public function testRenewsAnExpiringOrRejectedToken(): void
    {
        $connected = $this->loggedIn();
        $this->clock->advance(280);
        $connected->sendRequest(new \Nyholm\Psr7\Request('GET', self::SERVER));
        self::assertSame('Bearer a2', $this->lastRequest()->getHeaderLine('Authorization'));

        $this->challenges = [[401, 'Bearer error="invalid_token"']];
        $response = $connected->sendRequest(new \Nyholm\Psr7\Request('GET', self::SERVER));
        self::assertSame(200, $response->getStatusCode());
        self::assertSame('Bearer a3', $this->lastRequest()->getHeaderLine('Authorization'));
    }

    public function testAsksForAHigherScopeAtMostTwice(): void
    {
        $connected = $this->loggedIn();
        $this->challenges = [[403, 'Bearer error="insufficient_scope", scope="admin"']];
        try {
            $connected->sendRequest(new \Nyholm\Psr7\Request('GET', self::SERVER));
            self::fail('No login was asked for.');
        } catch (ZitadelLoginRequiredException $e) {
            self::assertStringContainsString('scope=admin', (string) $e->loginUrl?->getRawQuery());
        }

        $client = $this->client(stepUps: 0);
        $this->challenges = [[403, 'Bearer error="insufficient_scope", scope="admin"']];
        $this->expectException(ZitadelPermissionMissingException::class);
        $client->connectService(new ZitadelResourceUrl(self::SERVER))->sendRequest(new \Nyholm\Psr7\Request('GET', self::SERVER));
    }

    public function testRefusesAnotherOwnerAtTheCallback(): void
    {
        $client = $this->client();
        $state = $this->startLogin($client);
        $this->expectException(ZitadelCallbackInvalidException::class);

        $client->finish($this->request(query: ['code' => 'c', 'state' => $state]), 'intruder');
    }

    private function loggedIn(): \Psr\Http\Client\ClientInterface
    {
        $client = $this->client();
        $state = $this->startLogin($client);
        $client->finish($this->request(query: ['code' => 'c', 'state' => $state]), 'owner');

        return $client->connect(new ZitadelResourceUrl(self::SERVER), 'owner');
    }

    private function startLogin(ZitadelMcpClient $client): string
    {
        try {
            $client->connect(new ZitadelResourceUrl(self::SERVER), 'owner');
        } catch (ZitadelLoginRequiredException $e) {
            parse_str((string) $e->loginUrl?->getRawQuery(), $query);

            return is_string($query['state'] ?? null) ? $query['state'] : '';
        }
        self::fail('A login was not asked for.');
    }

    private function api(RequestInterface $request): ResponseInterface
    {
        if ($request->getHeaderLine('Authorization') === '') {
            return new Response(401);
        }
        [$status, $challenge] = array_shift($this->challenges) ?? [200, ''];

        return new Response($status, $challenge === '' ? [] : ['WWW-Authenticate' => $challenge]);
    }
}
