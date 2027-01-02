<?php

declare(strict_types=1);

namespace Zitadel\Auth\Client;

use Psr\Http\Client\ClientInterface;
use Psr\Http\Message\RequestInterface;
use Psr\Http\Message\ResponseInterface;
use Psr\Http\Message\ServerRequestInterface;
use Random\Randomizer;
use Zitadel\Auth\Credential\ZitadelRefreshToken;
use Zitadel\Auth\Credential\ZitadelSealer;
use Zitadel\Auth\Credential\ZitadelSecret;
use Zitadel\Auth\Failure\ZitadelCallbackInvalidException;
use Zitadel\Auth\Failure\ZitadelChallenge;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Failure\ZitadelIssuerMismatchException;
use Zitadel\Auth\Failure\ZitadelIssuerNotAllowedException;
use Zitadel\Auth\Failure\ZitadelLoginRefusedException;
use Zitadel\Auth\Failure\ZitadelLoginRequiredException;
use Zitadel\Auth\Failure\ZitadelPermissionMissingException;
use Zitadel\Auth\Failure\ZitadelServerRefusedException;
use Zitadel\Auth\Failure\ZitadelTokenInvalidException;
use Zitadel\Auth\Grant\ZitadelCodeGrant;
use Zitadel\Auth\Grant\ZitadelRefreshGrant;
use Zitadel\Auth\Grant\ZitadelServiceGrant;
use Zitadel\Auth\Grant\ZitadelTokenClient;
use Zitadel\Auth\Grant\ZitadelTokenSet;
use Zitadel\Auth\Identifier\ZitadelIssuer;
use Zitadel\Auth\Identifier\ZitadelResourceUrl;
use Zitadel\Auth\Identifier\ZitadelScope;
use Zitadel\Auth\Internal\Address;
use Zitadel\Auth\Internal\Base64Url;
use Zitadel\Auth\Internal\Json;
use Zitadel\Auth\Internal\Transport;
use Zitadel\Auth\Metadata\ZitadelDiscovery;
use Zitadel\Auth\Metadata\ZitadelServerMetadata;
use Zitadel\Auth\ZitadelAuth;

/**
 * Logs users in at MCP servers that are not known in advance (MCP authorization).
 *
 * Every address that a server names must be public, unless it is in `allowedPrivateHosts`.
 */
final readonly class ZitadelMcpClient
{
    private const int ATTEMPT_SECONDS = 600;
    private const int RECORD_SECONDS = 2_592_000;
    private const string PURPOSE = 'mcp-client';
    /** Start the scopes with a meaning of ZITADEL: the urn scopes of v4, and those of v5. */
    private const array RESERVED = ['urn:zitadel:', 'team:', 'idp:'];

    private Transport $transport;

    private ZitadelTokenStoreInterface $store;

    /** @var list<ZitadelRegistrationInterface> */
    private array $registrations;

    private ?string $redirectUrl;

    private ZitadelSealer $sealer;

    /** The registration of the application itself, for the servers of `$appClientServers`. */
    private ?ZitadelRegistrationInterface $application;

    /** @var list<string> the listed origins in their compared form */
    private array $appClientServers;

    /** Tokens without a user stay in this object only. */
    private ZitadelMemoryTokenStore $services;

    /**
     * @param list<ZitadelRegistrationInterface> $registrations tried in order. They replace the
     *                                client ID of the application.
     * @param list<ZitadelScope> $scopes asked for at every login
     * @param list<ZitadelIssuer>|null $allowedIssuers limits the login servers. Null allows every
     *                                one, an empty list none
     * @param list<ZitadelScope>|null $serverScopes the scopes that an MCP server may ask for, in its
     *                                discovery document or in a challenge. Null allows every scope
     *                                but the reserved `urn:zitadel:`, `team:` and `idp:` ones. A list
     *                                allows only its scopes, reserved ones included. It does not
     *                                limit `$scopes`.
     * @param list<string> $appClientServers the origins of the MCP servers, such as
     *                                `https://mcp.example.com`, for which the client uses the client ID
     *                                and credential of the application at its own issuer. Empty by default.
     */
    public function __construct(
        private ZitadelAuth $auth,
        array $registrations = [],
        ?ZitadelTokenStoreInterface $store = null,
        ?string $redirectUrl = null,
        private array $scopes = [],
        private ?array $allowedIssuers = null,
        private int $maxStepUps = 2,
        private ?array $serverScopes = null,
        array $appClientServers = [],
    ) {
        $this->services = new ZitadelMemoryTokenStore(clock: $auth->services->clock);
        $this->transport = new Transport($auth->services->http, $auth->options->allowedPrivateHosts);
        if ($store === null) {
            $auth->services->logger->warning('The MCP client keeps tokens in memory, so they are lost on restart.');
        }
        $this->store = $store ?? new ZitadelMemoryTokenStore(clock: $auth->services->clock);
        if ($redirectUrl !== null) {
            $uri = \Uri\Rfc3986\Uri::parse($redirectUrl);
            if ($uri === null || ($uri->getScheme() !== 'https' && !in_array($uri->getHost(), ['localhost', '127.0.0.1', '[::1]'], true))) {
                throw new ZitadelConfigInvalidException('redirectUrl', 'must be an https or loopback address');
            }
        }
        $this->redirectUrl = $redirectUrl ?? $auth->config->redirectUrl?->toRawString();
        // Without secrets the stored values are sealed with a key that lasts as long as the
        // process, under PHP-FPM one request. A store that outlives it could not be read again.
        $secrets = $auth->config->secrets;
        if ($secrets === [] && $store !== null && !$store instanceof ZitadelMemoryTokenStore) {
            throw new ZitadelConfigInvalidException('secrets', 'is required with a token store');
        }
        $this->sealer = new ZitadelSealer($secrets === [] ? [self::processSecret()] : $secrets);
        $this->registrations = $registrations;
        $this->appClientServers = array_map(self::listedOrigin(...), $appClientServers);
        $this->application = $registrations !== [] || $appClientServers === [] ? null : new ZitadelFixedRegistration(
            $auth->config->issuer,
            $auth->config->clientId ?? throw new ZitadelConfigInvalidException('clientId', 'is required for this client'),
            $auth->credential,
        );
    }

    /**
     * A client that adds the token of the owner to requests for this server only.
     *
     * @throws ZitadelLoginRequiredException with the address that starts the login
     */
    public function connect(ZitadelResourceUrl $server, string $owner): ClientInterface
    {
        if ($owner === '') {
            throw new ZitadelConfigInvalidException('owner', 'must not be empty');
        }
        $record = $this->load($this->key('token', $owner, $server->value));
        if ($record === null || (!isset($record['refresh']) && $this->now() >= $this->number($record, 'expires'))) {
            $this->startLogin($owner, $server);
        }

        return $this->client($server, $owner);
    }

    /**
     * Completes the login at the callback. The owner must be the one who started it.
     */
    public function finish(ServerRequestInterface $request, string $owner): ZitadelResourceUrl
    {
        $query = $request->getQueryParams();
        $state = $query['state'] ?? null;
        $stored = is_string($state) && $state !== '' ? $this->store->take($this->key('attempt', $state)) : null;
        $attempt = $stored === null ? null : $this->open($stored);
        if ($attempt === null || $owner === '' || ($attempt['owner'] ?? null) !== $owner) {
            throw new ZitadelCallbackInvalidException('No login matches the answer.');
        }
        $server = new ZitadelResourceUrl($this->text($attempt, 'server'));
        $issuer = new ZitadelIssuer($this->text($attempt, 'issuer'));
        $metadata = $this->loginServer($issuer);
        $iss = $query['iss'] ?? null;
        if (($iss === null && $metadata->sendsIssuerInAnswer()) || ($iss !== null && $iss !== $issuer->value)) {
            throw new ZitadelIssuerMismatchException('Another login server answered.');
        }
        if (isset($query['error'])) {
            throw ZitadelLoginRefusedException::because('The login server refused the login.');
        }
        $code = $query['code'] ?? null;
        if (!is_string($code) || $code === '') {
            throw new ZitadelCallbackInvalidException('The answer has no code.');
        }
        $client = $this->register($metadata, $server);
        if ($client->clientId->value !== ($attempt['clientId'] ?? null)) {
            throw new ZitadelCallbackInvalidException('The client of the login changed.');
        }
        $set = $this->tokens($issuer, $client)->send(
            new ZitadelCodeGrant($code, (string) $this->redirectUrl, $this->text($attempt, 'verifier'), [$server]),
        );
        unset($attempt['verifier']);
        // A renewal that runs now must not replace the new login.
        $name = $this->key('token', $owner, $server->value);
        $this->auth->services->locker->withLock($name, 30, 30, function () use ($name, $attempt, $set): null {
            $this->save($name, $this->keep($attempt, $set), self::RECORD_SECONDS);

            return null;
        });

        return $server;
    }

    /** A client with a token without a user (client credentials). */
    public function connectService(ZitadelResourceUrl $server): ClientInterface
    {
        $this->discover($server);

        return $this->client($server, null);
    }

    private function client(ZitadelResourceUrl $server, ?string $owner): ClientInterface
    {
        $send = fn(RequestInterface $request): ResponseInterface => $this->send($server, $owner, $request);

        return new readonly class ($send) implements ClientInterface {
            /** @param \Closure(RequestInterface): ResponseInterface $send */
            public function __construct(private \Closure $send) {}

            #[\Override]
            public function sendRequest(RequestInterface $request): ResponseInterface
            {
                return ($this->send)($request);
            }
        };
    }

    private function send(ZitadelResourceUrl $server, ?string $owner, RequestInterface $request): ResponseInterface
    {
        // The token never leaves the server it was asked for.
        if (!$this->covers($server, $request)) {
            throw new ZitadelConfigInvalidException('url', 'is not below the address of the server');
        }
        $current = $this->token($server, $owner, null);
        $response = $this->deliver($request, $current);
        $challenge = ZitadelChallenge::fromHeader($response->getHeaderLine('WWW-Authenticate'));
        $error = $challenge->parameters['error'] ?? null;
        $status = $response->getStatusCode();
        $weak = $status === 401 && $error === 'insufficient_user_authentication';
        if ($weak || ($status === 403 && $error === 'insufficient_scope')) {
            $steps = $this->number($current, 'stepUps');
            if ($owner === null || (!$weak && $steps >= $this->maxStepUps)) {
                throw new ZitadelPermissionMissingException('The server still asks for more permission.');
            }
            if (!$weak) {
                // Counted also when the user never finishes the new login.
                $this->count($server, $owner, ++$steps);
            }
            $this->startLogin(
                $owner,
                $server,
                $this->fromServer([...Json::strings($current['scopes'] ?? []), $challenge->parameters['scope'] ?? '']),
                array_intersect_key($challenge->parameters ?? [], ['acr_values' => '', 'max_age' => '']),
                $steps,
            );
        }
        if ($status === 401 && $error === 'invalid_token' && $request->getBody()->isSeekable()) {
            $request->getBody()->rewind();

            return $this->deliver($request, $this->token($server, $owner, $this->text($current, 'access')));
        }

        // A successful answer ends the operation, so the limit counts for each one and not for
        // the life of the token.
        if ($owner !== null && $status < 400 && $this->number($current, 'stepUps') > 0) {
            $this->count($server, $owner, 0);
        }

        return $response;
    }

    /** Changes the count of new logins, and nothing else of the stored token. */
    private function count(ZitadelResourceUrl $server, string $owner, int $stepUps): void
    {
        $name = $this->key('token', $owner, $server->value);
        $this->auth->services->locker->withLock($name, 30, 30, function () use ($name, $stepUps): null {
            $record = $this->load($name);
            if ($record !== null) {
                $this->save($name, [...$record, 'stepUps' => $stepUps], self::RECORD_SECONDS);
            }

            return null;
        });
    }

    /** @param array<string, mixed> $record */
    private function deliver(RequestInterface $request, array $record): ResponseInterface
    {
        return $this->transport->forward(
            $request->withHeader('Authorization', 'Bearer ' . $this->text($record, 'access')),
        );
    }

    /**
     * A usable token. A token equal to the rejected one is renewed.
     *
     * @return array<string, mixed>
     */
    private function token(ZitadelResourceUrl $server, ?string $owner, ?string $rejected): array
    {
        if ($owner !== null) {
            $name = $this->key('token', $owner, $server->value);

            return $this->auth->services->locker->withLock(
                $name,
                30,
                30,
                fn(): array => $this->renew($name, $server, $owner, $rejected),
            );
        }
        $cached = $this->services->get($server->value);
        $held = $cached === null ? null : Json::object($cached);
        if ($held !== null && $held['access'] !== $rejected && $this->now() + 30 < $this->number($held, 'expires')) {
            return $held;
        }
        [$metadata, $scopes] = $this->discover($server);
        $set = $this->tokens($metadata->issuer, $this->register($metadata, $server))->send(new ZitadelServiceGrant(
            [...array_map(static fn(string $s): ZitadelScope => new ZitadelScope($s), $scopes), ...$this->scopes],
            $server,
        ));

        $record = $this->keep([], $set);
        $this->services->put($server->value, Json::encode($record));

        return $record;
    }

    private function covers(ZitadelResourceUrl $server, RequestInterface $request): bool
    {
        $base = new \Uri\Rfc3986\Uri($server->value);
        $uri = $request->getUri();
        $path = rtrim($base->getRawPath(), '/');
        $default = $base->getScheme() === 'https' ? 443 : 80;

        return strcasecmp($uri->getScheme(), (string) $base->getScheme()) === 0
            && strcasecmp($uri->getHost(), (string) $base->getRawHost()) === 0
            && ($uri->getPort() ?? $default) === ($base->getPort() ?? $default)
            && array_all(explode('/', $uri->getPath()), self::isPlain(...))
            && ($uri->getPath() === $path || str_starts_with($uri->getPath(), $path . '/'));
    }

    /**
     * Reads the record again inside the lock, because another worker can have renewed it.
     *
     * @return array<string, mixed>
     */
    private function renew(string $name, ZitadelResourceUrl $server, string $owner, ?string $rejected): array
    {
        $record = $this->load($name);
        if ($record !== null && ($record['access'] ?? null) !== $rejected && $this->now() + 30 < $this->number($record, 'expires')) {
            return $record;
        }
        if ($record === null || !is_string($record['refresh'] ?? null)) {
            $this->startLogin($owner, $server);
        }
        $issuer = new ZitadelIssuer($this->text($record, 'issuer'));
        $client = $this->register($this->loginServer($issuer), $server);
        // A refresh token goes only to the client that got it.
        if ($client->clientId->value !== ($record['clientId'] ?? null)) {
            $this->startLogin($owner, $server);
        }
        try {
            $set = $this->tokens($issuer, $client)->send(
                new ZitadelRefreshGrant(new ZitadelRefreshToken($this->text($record, 'refresh')), resource: $server),
            );
        } catch (ZitadelServerRefusedException $e) {
            if ($e->serverError !== 'invalid_grant') {
                throw $e;
            }
            $this->startLogin($owner, $server);
        }
        $record = $this->keep($record, $set);
        $this->save($name, $record, self::RECORD_SECONDS);

        return $record;
    }

    /**
     * Records an attempt and throws the exception that carries its address.
     *
     * @param list<string> $extra further scopes
     * @param array<string, string> $parameters further parameters of the login
     */
    private function startLogin(
        string $owner,
        ZitadelResourceUrl $server,
        array $extra = [],
        array $parameters = [],
        int $stepUps = 0,
    ): never {
        $redirect = $this->redirectUrl ?? throw new ZitadelConfigInvalidException('redirectUrl', 'is required for web login');
        [$metadata, $scopes] = $this->discover($server);
        $client = $this->register($metadata, $server);
        $all = [...$scopes, ...$extra, ...array_map(static fn(ZitadelScope $s): string => $s->value, $this->scopes)];
        if (in_array('offline_access', $metadata->strings('scopes_supported'), true)) {
            $all[] = 'offline_access';
        }
        $all = array_values(array_unique($all));
        sort($all);
        $random = new Randomizer($this->auth->services->random);
        $state = Base64Url::encode($random->getBytes(32));
        $verifier = Base64Url::encode($random->getBytes(32));
        $this->save($this->key('attempt', $state), [
            'owner' => $owner,
            'server' => $server->value,
            'issuer' => $metadata->issuer->value,
            'clientId' => $client->clientId->value,
            'scopes' => $all,
            'verifier' => $verifier,
            'stepUps' => $stepUps,
        ], self::ATTEMPT_SECONDS);
        $address = $metadata->endpoint('authorization_endpoint');
        $query = http_build_query(array_filter([
            ...$parameters,
            'response_type' => 'code',
            'client_id' => $client->clientId->value,
            'redirect_uri' => $redirect,
            'state' => $state,
            'code_challenge' => Base64Url::encode(hash('sha256', $verifier, true)),
            'code_challenge_method' => 'S256',
            'resource' => $server->value,
            'scope' => implode(' ', $all),
        ], static fn(string $v): bool => $v !== ''), '', '&', PHP_QUERY_RFC3986);
        $existing = $address->getRawQuery();

        throw new ZitadelLoginRequiredException($address->withQuery(($existing === null ? '' : $existing . '&') . $query));
    }

    /**
     * Finds the login server of an MCP server (RFC 9728, RFC 8414).
     *
     * @return array{ZitadelServerMetadata, list<string>} the metadata and the scopes to ask for
     */
    private function discover(ZitadelResourceUrl $server): array
    {
        $base = new \Uri\Rfc3986\Uri($server->value);
        $origin = $base->getScheme() . '://' . $base->getRawHost() . ($base->getPort() === null ? '' : ':' . $base->getPort());
        $challenge = ZitadelChallenge::fromHeader($this->fetch($server->value)[2]);
        $path = rtrim($base->getRawPath(), '/');
        $named = $challenge?->parameters['resource_metadata'] ?? null;
        $lookups = $named !== null ? [[$named, $server->value]] : [
            [$origin . '/.well-known/oauth-protected-resource' . $path, $server->value],
            [$origin . '/.well-known/oauth-protected-resource', $origin],
        ];
        foreach ($lookups as [$address, $resource]) {
            [$status, $body] = $this->fetch($address);
            if ($status !== 200) {
                continue;
            }
            $document = Json::object($body);
            $declared = $document['resource'] ?? null;
            if (!is_string($declared) || rtrim($declared, '/') !== rtrim($resource, '/')) {
                break;
            }
            $allowed = $this->allowedIssuers === null ? null : array_map(static fn(ZitadelIssuer $i): string => $i->value, $this->allowedIssuers);
            $issuers = array_filter(
                Json::strings($document['authorization_servers'] ?? []),
                static fn(string $i): bool => $allowed === null || in_array($i, $allowed, true),
            );
            $issuer = array_first($issuers) ?? throw new ZitadelIssuerNotAllowedException('No allowed login server.');
            $scopes = array_values(array_filter(explode(' ', $challenge?->parameters['scope'] ?? ''), static fn(string $s): bool => $s !== ''));

            return [
                $this->loginServer(new ZitadelIssuer($issuer)),
                $this->fromServer($scopes !== [] ? $scopes : Json::strings($document['scopes_supported'] ?? [])),
            ];
        }
        throw new ZitadelServerRefusedException('The server does not say where to log in.');
    }

    /**
     * Keeps the scopes that a server may ask for. One entry of a server can hold several scopes,
     * because a space separates them in the request.
     *
     * @param list<string> $entries
     * @return list<string>
     */
    private function fromServer(array $entries): array
    {
        $allowed = $this->serverScopes === null ? null : array_map(static fn(ZitadelScope $s): string => $s->value, $this->serverScopes);
        $scopes = preg_split('/\s+/', implode(' ', $entries), -1, PREG_SPLIT_NO_EMPTY);

        return array_values(array_filter(
            $scopes === false ? [] : $scopes,
            static fn(string $scope): bool => $allowed !== null
                ? in_array($scope, $allowed, true)
                : !array_any(self::RESERVED, static fn(string $start): bool => str_starts_with(strtolower($scope), $start)),
        ));
    }

    private function loginServer(ZitadelIssuer $issuer): ZitadelServerMetadata
    {
        $uri = new \Uri\Rfc3986\Uri($issuer->value);
        $origin = $uri->getScheme() . '://' . $uri->getRawHost() . ($uri->getPort() === null ? '' : ':' . $uri->getPort());
        $path = rtrim($uri->getRawPath(), '/');
        $addresses = [
            $origin . '/.well-known/oauth-authorization-server' . $path,
            $origin . '/.well-known/openid-configuration' . $path,
            ...($path === '' ? [] : [$origin . $path . '/.well-known/openid-configuration']),
        ];
        foreach ($addresses as $address) {
            [$status, $body] = $this->fetch($address);
            if ($status !== 200) {
                continue;
            }
            $metadata = ZitadelServerMetadata::fromArray($issuer, Json::object($body) ?? []);
            if (!in_array('S256', $metadata->strings('code_challenge_methods_supported'), true)) {
                break;
            }

            return $metadata;
        }
        throw new ZitadelServerRefusedException('The login server cannot be used.');
    }

    /** @return array{int, string, string} status, body and challenge */
    private function fetch(string $address): array
    {
        $uri = \Uri\Rfc3986\Uri::parse($address);
        $scheme = $uri?->getScheme();
        if (
            $uri === null || $uri->getRawUserInfo() !== null || $uri->getRawFragment() !== null
            || ($scheme !== 'https' && !($scheme === 'http' && Address::isLoopback((string) $uri->getHost())))
        ) {
            throw new ZitadelServerRefusedException('An address is not safe.');
        }
        $request = $this->auth->services->http->requestFactory->createRequest('GET', $address)
            ->withHeader('Accept', 'application/json, text/event-stream');
        [$status, $body, $response] = $this->transport->send($request);

        return [$status, $body, $response->getHeaderLine('WWW-Authenticate')];
    }

    private function register(ZitadelServerMetadata $metadata, ZitadelResourceUrl $server): ZitadelRegisteredClient
    {
        $registrations = $this->registrations;
        // Judged by the address that the developer gave, not by what the server says.
        if ($this->application !== null && in_array(self::origin($server->value), $this->appClientServers, true)) {
            $registrations = [$this->application];
        }
        foreach ($registrations as $registration) {
            $client = $registration->client($metadata);
            if ($client !== null) {
                return $client;
            }
        }
        throw new ZitadelServerRefusedException('No client ID for this login server.');
    }

    private function tokens(ZitadelIssuer $issuer, ZitadelRegisteredClient $client): ZitadelTokenClient
    {
        // The login server was chosen by a stranger, so none of its hosts is trusted.
        $hosts = $this->auth->options->allowedPrivateHosts;
        $discovery = new ZitadelDiscovery($issuer, $this->auth->services->http, $this->auth->services->cache, $hosts, clock: $this->auth->services->clock);

        return new ZitadelTokenClient($this->auth->services, $discovery, $client->credential, $hosts);
    }

    /**
     * @param array<string, mixed> $record
     * @return array<string, mixed>
     */
    private function keep(array $record, ZitadelTokenSet $set): array
    {
        $record['access'] = $set->accessToken->reveal();
        if ($set->refreshToken !== null) {
            $record['refresh'] = $set->refreshToken->reveal();
        }
        $record['expires'] = $set->expiresAt ?? $this->now() + 3600;

        return $record;
    }

    /** @param array<string, mixed> $record */
    private function save(string $key, array $record, int $lifeSeconds): void
    {
        $value = Json::encode($record);
        $sealed = $this->sealer->seal(self::PURPOSE, $value);
        if ($this->store instanceof ZitadelMemoryTokenStore) {
            $this->store->putOwned($this->text($record, 'owner'), $key, $sealed, $lifeSeconds);

            return;
        }
        $this->store->put($key, $sealed, $lifeSeconds);
    }

    /** @return array<string, mixed>|null */
    private function load(string $key): ?array
    {
        $value = $this->store->get($key);

        return $value === null ? null : $this->open($value);
    }

    /** @return array<string, mixed>|null */
    private function open(string $value): ?array
    {
        try {
            return Json::object($this->sealer->open(self::PURPOSE, $value));
        } catch (ZitadelTokenInvalidException) {
            return null;
        }
    }

    private static function processSecret(): ZitadelSecret
    {
        static $secret = null;

        return $secret instanceof ZitadelSecret ? $secret : $secret = new ZitadelSecret(Base64Url::encode(random_bytes(32)));
    }

    /** The scheme, host and effective port of an address. */
    private static function origin(string $address): string
    {
        $uri = new \Uri\Rfc3986\Uri($address);
        $scheme = strtolower((string) $uri->getScheme());

        return $scheme . '://' . strtolower((string) $uri->getHost()) . ':' . ($uri->getPort() ?? ($scheme === 'https' ? 443 : 80));
    }

    /** The compared form of one entry of `$appClientServers`, which is an origin and no more. */
    private static function listedOrigin(string $entry): string
    {
        $uri = \Uri\Rfc3986\Uri::parse($entry);
        $host = (string) $uri?->getHost();
        $scheme = $uri?->getScheme();
        if (
            $uri === null || $host === '' || str_contains($host, '*') || str_contains($host, '%')
            || $uri->getRawUserInfo() !== null || $uri->getRawQuery() !== null || $uri->getRawFragment() !== null
            || !in_array($uri->getRawPath(), ['', '/'], true)
            || ($scheme !== 'https' && !($scheme === 'http' && Address::isLoopback($host)))
        ) {
            throw new ZitadelConfigInvalidException('appClientServers', 'must hold origins, such as https://mcp.example.com');
        }

        return self::origin($entry);
    }

    /** True for a path segment that no server can read as another path. */
    private static function isPlain(string $segment): bool
    {
        $decoded = rawurldecode($segment);

        return $decoded !== '.' && $decoded !== '..' && !str_contains($decoded, '/') && !str_contains($decoded, '\\');
    }

    private function key(string ...$parts): string
    {
        return 'zitadel:mcp:' . hash('sha256', implode("\0", $parts));
    }

    /** @param array<string, mixed> $record */
    private function text(array $record, string $name): string
    {
        $value = $record[$name] ?? null;

        return is_string($value) && $value !== '' ? $value : throw new ZitadelCallbackInvalidException('A stored record is damaged.');
    }

    /** @param array<string, mixed> $record */
    private function number(array $record, string $name): int
    {
        $value = $record[$name] ?? null;

        return is_int($value) ? $value : 0;
    }

    private function now(): int
    {
        return $this->auth->services->clock->now()->getTimestamp();
    }
}
