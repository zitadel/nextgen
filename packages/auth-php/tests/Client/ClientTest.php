<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Client;

use Nyholm\Psr7\Response;
use PHPUnit\Framework\Attributes\DataProvider;
use Psr\Http\Client\ClientInterface;
use Psr\Http\Message\RequestInterface;
use Psr\Http\Message\ResponseInterface;
use Zitadel\Auth\Client\ZitadelFixedRegistration;
use Zitadel\Auth\Client\ZitadelMcpClient;
use Zitadel\Auth\Client\ZitadelMemoryTokenStore;
use Zitadel\Auth\Config\ZitadelAuthConfig;
use Zitadel\Auth\Failure\ZitadelCallbackInvalidException;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Failure\ZitadelIssuerNotAllowedException;
use Zitadel\Auth\Failure\ZitadelLoginRefusedException;
use Zitadel\Auth\Failure\ZitadelLoginRequiredException;
use Zitadel\Auth\Failure\ZitadelPermissionMissingException;
use Zitadel\Auth\Failure\ZitadelServerRefusedException;
use Zitadel\Auth\Identifier\ZitadelClientId;
use Zitadel\Auth\Identifier\ZitadelIssuer;
use Zitadel\Auth\Identifier\ZitadelResourceUrl;
use Zitadel\Auth\Identifier\ZitadelScope;
use Zitadel\Auth\Internal\Transport;
use Zitadel\Auth\Port\ZitadelHttpClient;
use Zitadel\Auth\Testkit\ZitadelScriptedTransport;
use Zitadel\Auth\Tests\McpTestCase;
use Zitadel\Auth\ZitadelAuth;
use Zitadel\Auth\ZitadelAuthOptions;

final class ClientTest extends McpTestCase
{
    private const string SERVER = 'https://mcp.test/mcp';

    private ZitadelScriptedTransport $transport;

    private int $issued = 0;

    private bool $refused = false;

    /** @var list<string> the scopes that the discovery document of the server names */
    private array $offered = [];

    /** @var list<array{int, string}> the next answers of the MCP server: status and challenge */
    private array $challenges = [];

    #[DataProvider('connectLogsInAndCallsTheServerProvider')]
    public function testConnectLogsInAndCallsTheServer(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure(self): void}> */
    public static function connectLogsInAndCallsTheServerProvider(): iterable
    {
        yield 'sends the token of the owner after the login' => [static fn(self $t) => $t->logsInAndAddsTheTokenForThisServerOnly()];
        yield 'a metadata document of another server' => [static fn(self $t) => $t->refusesAMetadataDocumentOfAnotherServer()];
        yield 'another owner at the callback' => [static fn(self $t) => $t->refusesAnotherOwnerAtTheCallback()];
        yield 'completes a login once, and only for its owner' => [static fn(self $t) => $t->usesTheAttemptUp()];
        yield 'a connection belongs to its owner' => [static fn(self $t) => $t->connectsTheOwnerOnly()];
        yield 'takes no reserved scope by default' => [static fn(self $t) => $t->asksOnlyForScopes(null, ['admin', 'mail'])];
        yield 'takes only the listed server scopes' => [static fn(self $t) => $t->asksOnlyForScopes([new ZitadelScope('mail'), new ZitadelScope('team:1')], ['mail', 'team:1'])];
        yield 'takes no server scope for an empty list' => [static fn(self $t) => $t->asksOnlyForScopes([], [])];
    }

    #[DataProvider('connectRefusesPrivateAndPlainAddressesCases')]
    public function testConnectRefusesPrivateAndPlainAddresses(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure(self): void}> */
    public static function connectRefusesPrivateAndPlainAddressesCases(): iterable
    {
        foreach (['http://127.0.0.1:9/mcp', 'https://169.254.169.254/x'] as $address) {
            yield 'private: ' . $address => [static fn(self $t) => $t->refusesAServer($address, 'u', ZitadelServerRefusedException::class)];
        }
        foreach (['http://mcp.example.com/x', 'https://mcp.example.com/x#f', 'ftp://x'] as $address) {
            yield 'not an address: ' . $address => [static fn(self $t) => $t->refusesAServer($address, 'u', ZitadelConfigInvalidException::class)];
        }
        yield 'no owner' => [static fn(self $t) => $t->refusesAServer('https://mcp.example.com/x', '', ZitadelConfigInvalidException::class)];
    }

    #[DataProvider('onlyPublicAddressesAreDialedProvider')]
    #[DataProvider('onlyPublicAddressesAreDialedRestProvider')]
    public function testOnlyPublicAddressesAreDialed(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure(self): void}> */
    public static function onlyPublicAddressesAreDialedProvider(): iterable
    {
        yield 'refuses a name that answers with a private address while it connects: 127.0.0.1' => [static fn(self $t) => $t->neverDials('127.0.0.1')];
        yield 'refuses a name that answers with a private address while it connects: [::1]' => [static fn(self $t) => $t->neverDials('[::1]')];
        yield 'refuses a name that answers with a private address while it connects: 169.254.169.254' => [static fn(self $t) => $t->neverDials('169.254.169.254')];
        yield 'refuses a name that answers with a private address while it connects: 10.0.0.1' => [static fn(self $t) => $t->neverDials('10.0.0.1')];
        yield 'refuses a name that answers with a private address while it connects: 100.100.100.200' => [static fn(self $t) => $t->neverDials('100.100.100.200')];
        yield 'refuses a name that answers with a private address while it connects: 0.0.0.0' => [static fn(self $t) => $t->neverDials('0.0.0.0')];
        yield 'refuses a name that answers with a private address while it connects: [::ffff:127.0.0.1]' => [static fn(self $t) => $t->neverDials('[::ffff:127.0.0.1]')];
        yield 'refuses a name that answers with a private address while it connects: [64:ff9b::a9fe:a9fe]' => [static fn(self $t) => $t->neverDials('[64:ff9b::a9fe:a9fe]')];
    }

    /** @return iterable<string, array{\Closure(self): void}> */
    public static function onlyPublicAddressesAreDialedRestProvider(): iterable
    {
        yield 'refuses a name that answers with a private address while it connects: [64:ff9b:1::a00:1]' => [static fn(self $t) => $t->neverDials('[64:ff9b:1::a00:1]')];
        yield 'refuses a name that answers with a private address while it connects: [2002:7f00:1::]' => [static fn(self $t) => $t->neverDials('[2002:7f00:1::]')];
        yield 'refuses a name that answers with a private address while it connects: [::127.0.0.1]' => [static fn(self $t) => $t->neverDials('[::127.0.0.1]')];
        yield 'refuses a name that answers with a private address while it connects: 198.18.0.1' => [static fn(self $t) => $t->neverDials('198.18.0.1')];
        yield 'refuses a name that answers with a private address while it connects: 198.19.255.1' => [static fn(self $t) => $t->neverDials('198.19.255.1')];
        yield 'refuses a name that answers with a private address while it connects: 192.0.0.192' => [static fn(self $t) => $t->neverDials('192.0.0.192')];
        yield 'refuses a name that answers with a private address while it connects: 240.0.0.1' => [static fn(self $t) => $t->neverDials('240.0.0.1')];
        yield 'refuses a name that answers with a private address while it connects: [2001::1]' => [static fn(self $t) => $t->neverDials('[2001::1]')];
    }

    #[DataProvider('renewalAndStepUpsProvider')]
    public function testRenewalAndStepUps(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure(self): void}> */
    public static function renewalAndStepUpsProvider(): iterable
    {
        yield 'renews before expiry and after invalid_token' => [static fn(self $t) => $t->renewsAnExpiringOrRejectedToken()];
        yield 'starts a new login with the larger scope, at most twice' => [static fn(self $t) => $t->asksForAHigherScopeAtMostTwice()];
        yield 'a step-up for each operation' => [static fn(self $t) => $t->countsStepUpsForEachOperation()];
        yield 'abandoned logins count' => [static fn(self $t) => $t->countsAbandonedStepUps()];
        yield 'a refused login' => [static fn(self $t) => $t->saysThatTheLoginWasRefused()];
        yield 'sealed without secrets' => [static fn(self $t) => $t->sealsWithoutSecrets()];
        yield 'no allowed issuer' => [static fn(self $t) => $t->allowsNoIssuerWithAnEmptyList()];
        yield 'a redirect address' => [static fn(self $t) => $t->refusesAPlainRedirectAddress()];
        yield 'a redirect of the server' => [static fn(self $t) => $t->refusesARedirectOfTheServer()];
        yield 'a refused renewal' => [static fn(self $t) => $t->logsInAgainAfterARefusedRenewal()];
    }

    /** @return iterable<string, array{list<string>, string, bool}> */
    public static function appClientServerProvider(): iterable
    {
        yield 'the listed origin' => [['https://mcp.example.com'], 'https://mcp.example.com/mcp', true];
        yield 'a trailing slash' => [['https://mcp.example.com/'], 'https://mcp.example.com/mcp', true];
        yield 'the default port' => [['https://mcp.example.com:443'], 'https://mcp.example.com/mcp', true];
        yield 'another letter case' => [['https://MCP.example.com'], 'https://mcp.example.com/mcp', true];
        yield 'a local server' => [['http://localhost:3000'], 'http://localhost:3000/mcp', true];
        yield 'an empty list' => [[], 'https://mcp.example.com/mcp', false];
        yield 'another host' => [['https://mcp.example.com'], 'https://other.example.com/mcp', false];
        yield 'a subdomain' => [['https://example.com'], 'https://mcp.example.com/mcp', false];
        yield 'a longer host' => [['https://mcp.example.com'], 'https://mcp.example.com.other.test/mcp', false];
        yield 'another port' => [['https://mcp.example.com'], 'https://mcp.example.com:8443/mcp', false];
        yield 'another scheme' => [['https://localhost:3000'], 'http://localhost:3000/mcp', false];
    }

    /** @param list<string> $listed */
    #[DataProvider('appClientServerProvider')]
    public function testAppClientServerVectors(array $listed, string $server, bool $used): void
    {
        self::assertSame($used, $this->usesTheApplication($listed, $server));
    }

    /** @return iterable<string, array{string}> */
    public static function refusedAppClientEntryProvider(): iterable
    {
        yield 'refuses the entry ""' => [''];
        yield 'refuses the entry "mcp.example.com"' => ['mcp.example.com'];
        yield 'refuses the entry "http://mcp.example.com"' => ['http://mcp.example.com'];
        yield 'refuses the entry "ftp://mcp.example.com"' => ['ftp://mcp.example.com'];
        yield 'refuses the entry "https://mcp.example.com/mcp"' => ['https://mcp.example.com/mcp'];
        yield 'refuses the entry "https://mcp.example.com?a=1"' => ['https://mcp.example.com?a=1'];
        yield 'refuses the entry "https://mcp.example.com#a"' => ['https://mcp.example.com#a'];
        yield 'refuses the entry "https://user@mcp.example.com"' => ['https://user@mcp.example.com'];
        yield 'refuses the entry "https://*.example.com"' => ['https://*.example.com'];
    }

    #[DataProvider('refusedAppClientEntryProvider')]
    public function testRefusesTheAppClientEntry(string $entry): void
    {
        try {
            new ZitadelMcpClient($this->auth(), appClientServers: [$entry]);
            self::fail('The entry was accepted.');
        } catch (ZitadelConfigInvalidException $e) {
            self::assertSame('appClientServers', $e->field);
        }
    }

    /**
     * Whether the login at this server is asked for with the client ID of the application.
     *
     * @param list<string> $listed
     */
    private function usesTheApplication(array $listed, string $server): bool
    {
        $issuer = $this->config()->issuer->value;
        $transport = new ZitadelScriptedTransport(static function (RequestInterface $request) use ($server, $issuer): ResponseInterface {
            $json = static fn(array $body): Response => new Response(200, [], (string) json_encode($body));
            $path = $request->getUri()->getPath();

            return match (true) {
                str_starts_with($path, '/.well-known/oauth-protected-resource') => $json(['resource' => $server, 'authorization_servers' => [$issuer]]),
                str_starts_with($path, '/.well-known/oauth-authorization-server') => $json([
                    'issuer' => $issuer,
                    'authorization_endpoint' => $issuer . '/authorize',
                    'token_endpoint' => $issuer . '/token',
                    'code_challenge_methods_supported' => ['S256'],
                ]),
                default => new Response(401),
            };
        });
        $hosts = [(string) parse_url($server, PHP_URL_HOST), (string) parse_url($issuer, PHP_URL_HOST)];
        $auth = new ZitadelAuth(
            $this->config(),
            ZitadelHttpClient::from($transport, $this->factory),
            $this->cache,
            new ZitadelAuthOptions(clock: $this->clock, allowedPrivateHosts: $hosts),
        );
        try {
            new ZitadelMcpClient($auth, appClientServers: $listed)->connect(new ZitadelResourceUrl($server), 'owner');
        } catch (ZitadelLoginRequiredException $e) {
            parse_str((string) $e->loginUrl?->getRawQuery(), $query);

            return ($query['client_id'] ?? null) === self::CLIENT;
        } catch (ZitadelServerRefusedException $e) {
            self::assertStringContainsString('No client ID', $e->getMessage());

            return false;
        }
        self::fail('No login was asked for.');
    }

    /** The state of the login that the request asks for. */
    private function newLogin(ClientInterface $connected, RequestInterface $request): string
    {
        try {
            $connected->sendRequest($request);
        } catch (\Throwable $e) {
            self::assertInstanceOf(ZitadelLoginRequiredException::class, $e);
            parse_str((string) $e->loginUrl?->getRawQuery(), $query);
            self::assertIsString($query['state'] ?? null);

            return $query['state'];
        }
        self::fail('No login was asked for.');
    }

    #[DataProvider('theTokenStaysBelowTheServerAddressCases')]
    public function testTheTokenStaysBelowTheServerAddress(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure(self): void}> */
    public static function theTokenStaysBelowTheServerAddressCases(): iterable
    {
        foreach (self::targets() as $name => $row) {
            yield 'target: ' . self::named($name, $row) => [static fn(self $t) => $t->addsTheTokenOnlyUnderTheAddressOfTheServer(...$row)];
        }
    }

    /**
     * The server names scopes in its discovery document and in a challenge.
     *
     * @param list<ZitadelScope>|null $allowed
     * @param list<string> $expected
     */
    private function asksOnlyForScopes(?array $allowed, array $expected): void
    {
        $this->offered = ['mail URN:zitadel:iam:org:project:id:zitadel:aud', 'idp:9', 'team:1'];
        $client = $this->client(serverScopes: $allowed);
        $asked = static function (\Closure $job): array {
            try {
                $job();
            } catch (ZitadelLoginRequiredException $e) {
                parse_str((string) $e->loginUrl?->getRawQuery(), $query);
                $scope = is_string($query['scope'] ?? null) ? $query['scope'] : '';

                return [$query['state'] ?? '', $scope === '' ? [] : explode(' ', $scope)];
            }
            self::fail('No login was asked for.');
        };
        [$state, $first] = $asked(static fn() => $client->connect(new ZitadelResourceUrl(self::SERVER), 'owner'));
        self::assertSame(array_values(array_diff($expected, ['admin'])), $first);

        self::assertIsString($state);
        $client->finish($this->request(query: ['code' => 'c', 'state' => $state]), 'owner');
        $connected = $client->connect(new ZitadelResourceUrl(self::SERVER), 'owner');
        $this->challenges = [[403, 'Bearer error="insufficient_scope", scope="admin team:2 urn:zitadel:x"']];
        [, $second] = $asked(static fn() => $connected->sendRequest(new \Nyholm\Psr7\Request('GET', self::SERVER)));
        self::assertSame($expected, $second);
    }

    private function logsInAndAddsTheTokenForThisServerOnly(): void
    {
        $client = $this->client();
        $server = new ZitadelResourceUrl(self::SERVER);
        try {
            $client->connect($server, 'owner');
            self::fail('A login was not asked for.');
        } catch (\Throwable $e) {
            self::assertInstanceOf(ZitadelLoginRequiredException::class, $e);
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
        $this->throws(ZitadelConfigInvalidException::class, static fn() => $connected->sendRequest(new \Nyholm\Psr7\Request('POST', 'https://evil.test/mcp')));
        self::assertSame(self::SERVER, (string) $this->lastRequest()->getUri());

        $this->throws(ZitadelCallbackInvalidException::class, fn() => $client->finish($callback, 'owner'));
    }

    private function refusesAMetadataDocumentOfAnotherServer(): void
    {
        $this->throws(ZitadelServerRefusedException::class, fn() => $this->client(resource: 'https://evil.test/mcp')->connect(new ZitadelResourceUrl(self::SERVER), 'owner'));
    }

    private function lastRequest(): RequestInterface
    {
        return array_last($this->transport->requests) ?? self::fail('No request was sent.');
    }

    /** @param list<ZitadelScope>|null $serverScopes */
    private function client(string $resource = self::SERVER, int $stepUps = 2, ?array $serverScopes = null): ZitadelMcpClient
    {
        $this->transport = new ZitadelScriptedTransport(function (RequestInterface $request) use ($resource): ResponseInterface {
            $json = static fn(array $body): Response => new Response(200, [], (string) json_encode($body));

            return match ((string) $request->getUri()) {
                'https://mcp.test/.well-known/oauth-protected-resource/mcp' => $json(['resource' => $resource, 'authorization_servers' => ['https://login.test'], 'scopes_supported' => $this->offered]),
                'https://login.test/.well-known/oauth-authorization-server' => $json([
                    'issuer' => 'https://login.test',
                    'authorization_endpoint' => 'https://login.test/authorize',
                    'token_endpoint' => 'https://login.test/token',
                    'code_challenge_methods_supported' => ['S256'],
                ]),
                'https://login.test/.well-known/openid-configuration' => new Response(404),
                'https://login.test/token' => $this->refused ? new Response(400, [], '{"error":"invalid_grant"}') : $json(['access_token' => 'a' . ++$this->issued, 'refresh_token' => 'r', 'token_type' => 'Bearer', 'expires_in' => 300]),
                default => $this->api($request),
            };
        });
        $auth = new ZitadelAuth(
            $this->config(),
            ZitadelHttpClient::from($this->transport, $this->factory),
            $this->cache,
            // The test names do not resolve, so they count as private hosts that are allowed.
            new ZitadelAuthOptions(clock: $this->clock, allowedPrivateHosts: ['mcp.test', 'login.test']),
        );
        $registration = new \Zitadel\Auth\Client\ZitadelFixedRegistration(
            new \Zitadel\Auth\Identifier\ZitadelIssuer('https://login.test'),
            new \Zitadel\Auth\Identifier\ZitadelClientId('c'),
        );

        return new ZitadelMcpClient($auth, [$registration], maxStepUps: $stepUps, serverScopes: $serverScopes);
    }

    private function renewsAnExpiringOrRejectedToken(): void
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

    private function asksForAHigherScopeAtMostTwice(): void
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
        $this->throws(ZitadelPermissionMissingException::class, fn() => $client->connectService(new ZitadelResourceUrl(self::SERVER))->sendRequest(new \Nyholm\Psr7\Request('GET', self::SERVER)));
    }

    private function refusesAnotherOwnerAtTheCallback(): void
    {
        $client = $this->client();
        $state = $this->startLogin($client);
        $this->throws(ZitadelCallbackInvalidException::class, fn() => $client->finish($this->request(query: ['code' => 'c', 'state' => $state]), 'intruder'));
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
        } catch (\Throwable $e) {
            self::assertInstanceOf(ZitadelLoginRequiredException::class, $e);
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

    private function addsTheTokenOnlyUnderTheAddressOfTheServer(string $target, bool $covered): void
    {
        $client = new ZitadelMcpClient($this->auth());
        $covers = new \ReflectionMethod($client, 'covers');

        self::assertSame($covered, $covers->invoke(
            $client,
            new ZitadelResourceUrl('https://mcp.example.com/mcp'),
            new \Nyholm\Psr7\Request('GET', $target),
        ));
    }

    /** @return iterable<string, array{string, bool}> */
    public static function targets(): iterable
    {
        $base = 'https://mcp.example.com/mcp';
        yield 'below' => [$base . '/a/b.c', true];
        yield 'escaped space' => [$base . '/a%20b', true];
        yield 'encoded dots' => [$base . '/%2e%2e/other', false];
        yield 'mixed dots' => [$base . '/.%2E/other', false];
        yield 'one dot' => [$base . '/%2e/other', false];
        yield 'encoded slash' => [$base . '/..%2fother', false];
        yield 'encoded backslash' => [$base . '/..%5Cother', false];
        yield 'the address' => [$base, true];
        yield 'longer name' => [$base . 'x', false];
        yield 'dots' => [$base . '/../other', false];
        yield 'encoded path' => [$base . '/x%2F..%2F..%2Fother', false];
        yield 'plain dot' => [$base . '/./x', false];
    }

    private function usesTheAttemptUp(): void
    {
        $client = $this->client();
        $callback = $this->request(query: ['code' => 'c', 'state' => $this->startLogin($client)]);
        $this->throws(ZitadelCallbackInvalidException::class, static fn() => $client->finish($callback, 'intruder'));
        // The attempt is used up, also for the right owner.
        $this->throws(ZitadelCallbackInvalidException::class, static fn() => $client->finish($callback, 'owner'));
    }

    private function connectsTheOwnerOnly(): void
    {
        $client = $this->client();
        $client->finish($this->request(query: ['code' => 'c', 'state' => $this->startLogin($client)]), 'owner');
        $client->connect(new ZitadelResourceUrl(self::SERVER), 'owner');
        $this->throws(ZitadelLoginRequiredException::class, static fn() => $client->connect(new ZitadelResourceUrl(self::SERVER), 'another'));
    }

    /** @param class-string<\Throwable> $error */
    private function refusesAServer(string $address, string $owner, string $error): void
    {
        $client = new ZitadelMcpClient($this->auth());
        $this->throws($error, static fn() => $client->connect(new ZitadelResourceUrl($address), $owner));
    }

    private function neverDials(string $host): void
    {
        try {
            new Transport($this->http())->send(new \Nyholm\Psr7\Request('GET', 'https://' . $host . '/'));
            self::fail($host . ' was called.');
        } catch (ZitadelServerRefusedException $e) {
            self::assertStringContainsString('not public', $e->getMessage(), $host);
        }
    }

    private function connected(ZitadelMcpClient $client): ClientInterface
    {
        $client->finish($this->request(query: ['code' => 'c', 'state' => $this->startLogin($client)]), 'owner');

        return $client->connect(new ZitadelResourceUrl(self::SERVER), 'owner');
    }

    private function countsStepUpsForEachOperation(): void
    {
        $request = new \Nyholm\Psr7\Request('GET', self::SERVER);
        $client = $this->client();
        $connected = $this->connected($client);
        // The limit counts for each operation, so a third step-up later on is still possible.
        for ($round = 0; $round < 3; ++$round) {
            $this->challenges = [[403, 'Bearer error="insufficient_scope", scope="more"']];
            $client->finish($this->request(query: ['code' => 'c', 'state' => $this->newLogin($connected, $request)]), 'owner');
            self::assertSame(200, $connected->sendRequest($request)->getStatusCode(), 'after a step-up');
        }
    }

    private function countsAbandonedStepUps(): void
    {
        $request = new \Nyholm\Psr7\Request('GET', self::SERVER);
        $connected = $this->loggedIn();
        $challenge = [403, 'Bearer error="insufficient_scope", scope="more"'];
        foreach ([ZitadelLoginRequiredException::class, ZitadelLoginRequiredException::class, ZitadelPermissionMissingException::class] as $refusal) {
            $this->challenges = [$challenge];
            $this->throws($refusal, static fn() => $connected->sendRequest($request));
        }
    }

    private function saysThatTheLoginWasRefused(): void
    {
        $client = $this->client();
        $state = $this->startLogin($client);
        $this->throws(ZitadelLoginRefusedException::class, fn() => $client->finish($this->request(query: ['error' => 'access_denied', 'state' => $state]), 'owner'));
    }

    private function sealsWithoutSecrets(): void
    {
        $this->client();
        $config = new ZitadelAuthConfig(new ZitadelIssuer('https://login.test'), new ZitadelClientId('c'));
        $auth = new ZitadelAuth(
            $config,
            ZitadelHttpClient::from($this->transport, $this->factory),
            $this->cache,
            new ZitadelAuthOptions(clock: $this->clock, allowedPrivateHosts: ['mcp.test', 'login.test']),
        );
        $store = new ZitadelMemoryTokenStore(clock: $this->clock);
        $client = new ZitadelMcpClient($auth, [new ZitadelFixedRegistration(new ZitadelIssuer('https://login.test'), new ZitadelClientId('c'))], $store, 'https://app.test/callback');
        $state = $this->startLogin($client);
        $stored = $store->get('zitadel:mcp:' . hash('sha256', "attempt\0" . $state));

        self::assertIsString($stored);
        self::assertStringNotContainsString('verifier', $stored);
        // Another process could not open what this one stores in a shared store.
        $shared = self::createStub(\Zitadel\Auth\Client\ZitadelTokenStoreInterface::class);
        try {
            new ZitadelMcpClient($auth, store: $shared, redirectUrl: 'https://app.test/callback');
            self::fail('A shared store without secrets was accepted.');
        } catch (ZitadelConfigInvalidException $e) {
            self::assertSame('secrets', $e->field);
        }
    }

    private function allowsNoIssuerWithAnEmptyList(): void
    {
        $this->client();
        $config = $this->config();
        $auth = new ZitadelAuth($config, ZitadelHttpClient::from($this->transport, $this->factory), $this->cache, new ZitadelAuthOptions(clock: $this->clock, allowedPrivateHosts: ['mcp.test', 'login.test']));
        $client = new ZitadelMcpClient($auth, allowedIssuers: []);
        $this->throws(ZitadelIssuerNotAllowedException::class, static fn() => $client->connect(new ZitadelResourceUrl(self::SERVER), 'owner'));
    }

    private function refusesAPlainRedirectAddress(): void
    {
        $this->throws(ZitadelConfigInvalidException::class, fn() => new ZitadelMcpClient($this->auth(), redirectUrl: 'http://app.example.com/callback'));
    }

    private function refusesARedirectOfTheServer(): void
    {
        $connected = $this->loggedIn();
        $this->challenges = [[307, '']];
        $this->throws(ZitadelServerRefusedException::class, static fn() => $connected->sendRequest(new \Nyholm\Psr7\Request('GET', self::SERVER)));
    }

    private function logsInAgainAfterARefusedRenewal(): void
    {
        $connected = $this->connected($this->client());
        $this->refused = true;
        $this->challenges = [[401, 'Bearer error="invalid_token"']];
        $this->throws(ZitadelLoginRequiredException::class, static fn() => $connected->sendRequest(new \Nyholm\Psr7\Request('GET', self::SERVER)));
    }
}
