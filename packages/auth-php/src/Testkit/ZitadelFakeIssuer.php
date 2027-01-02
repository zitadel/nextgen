<?php

declare(strict_types=1);

namespace Zitadel\Auth\Testkit;

use Psr\Clock\ClockInterface;
use Psr\Http\Client\ClientInterface;
use Psr\Http\Message\RequestInterface;
use Psr\Http\Message\ResponseFactoryInterface;
use Psr\Http\Message\ResponseInterface;
use Psr\Http\Message\StreamFactoryInterface;
use Zitadel\Auth\Config\ZitadelAuthConfig;
use Zitadel\Auth\Credential\ZitadelAccessToken;
use Zitadel\Auth\Credential\ZitadelSecret;
use Zitadel\Auth\Grant\ZitadelTokenSet;
use Zitadel\Auth\Identifier\ZitadelAudience;
use Zitadel\Auth\Identifier\ZitadelClientId;
use Zitadel\Auth\Identifier\ZitadelIssuer;
use Zitadel\Auth\Identifier\ZitadelKeyId;
use Zitadel\Auth\Identifier\ZitadelScope;
use Zitadel\Auth\Identifier\ZitadelServerSessionId;
use Zitadel\Auth\Identifier\ZitadelSessionId;
use Zitadel\Auth\Identifier\ZitadelUserId;
use Zitadel\Auth\Internal\SystemClock;
use Zitadel\Auth\Jose\ZitadelClaims;
use Zitadel\Auth\Jose\ZitadelJwt;
use Zitadel\Auth\Jose\ZitadelPemSigner;
use Zitadel\Auth\Session\ZitadelUserSession;

/**
 * A login server in memory: discovery, keys, token, introspection and revocation, with real
 * signatures. Use it to test routes without a login server.
 */
final class ZitadelFakeIssuer implements ClientInterface
{
    public readonly ZitadelIssuer $issuer;

    public readonly ZitadelPemSigner $signer;

    /** @var list<RequestInterface> */
    public private(set) array $requests = [];

    /** @var array<string, array{int, array<string, mixed>}> */
    private array $answers = [];

    public function __construct(
        private readonly ResponseFactoryInterface $responses,
        private readonly StreamFactoryInterface $streams,
        string $issuer = 'https://issuer.example.com',
        private readonly ?ClockInterface $clock = null,
    ) {
        $this->issuer = new ZitadelIssuer($issuer);
        $key = openssl_pkey_new(['private_key_type' => OPENSSL_KEYTYPE_EC, 'curve_name' => 'prime256v1']);
        $pem = '';
        if ($key === false || !openssl_pkey_export($key, $pem) || !is_string($pem)) {
            throw new \RuntimeException('OpenSSL cannot make a key.');
        }
        $this->signer = new ZitadelPemSigner(new ZitadelSecret($pem), 'ES256', new ZitadelKeyId('fake-1'));
    }

    /**
     * Sets the answer of one path, such as `/token`.
     *
     * @param array<string, mixed> $body
     */
    public function answer(string $path, array $body, int $status = 200): void
    {
        $this->answers[$path] = [$status, $body];
    }

    /**
     * A signed token of this issuer.
     *
     * @param array<string, mixed> $claims they replace the defaults
     */
    public function sign(array $claims, int $now, string $type = 'at+jwt'): string
    {
        return ZitadelJwt::sign(
            $this->signer,
            [...['iss' => $this->issuer->value, 'iat' => $now, 'exp' => $now + 300], ...$claims],
            ['typ' => $type],
        );
    }

    /** A back-channel logout token for a user, for a server session or for both. */
    public function logoutToken(?ZitadelUserId $user = null, ?ZitadelServerSessionId $session = null): string
    {
        $now = $this->now();

        return $this->sign([
            'aud' => ['app'],
            'jti' => bin2hex(random_bytes(16)),
            'exp' => $now + 60,
            'events' => ['http://schemas.openid.net/event/backchannel-logout' => new \stdClass()],
            ...($user === null ? [] : ['sub' => $user->value]),
            ...($session === null ? [] : ['sid' => $session->value]),
        ], $now, 'logout+jwt');
    }

    /** A fake issuer with the factories of `nyholm/psr7`. */
    public static function create(?ClockInterface $clock = null): self
    {
        $factory = new \Nyholm\Psr7\Factory\Psr17Factory();

        return new self($factory, $factory, clock: $clock);
    }

    public function httpClient(): ClientInterface
    {
        return $this;
    }

    /** A configuration of an API or a tool that trusts this issuer. */
    public function config(): ZitadelAuthConfig
    {
        return new ZitadelAuthConfig($this->issuer, new ZitadelClientId('app'));
    }

    public function user(string $name): ZitadelFakeUser
    {
        return new ZitadelFakeUser(new ZitadelUserId($name), $this->token(...), $this->session(...));
    }

    public function token(ZitadelFakeUser $user, ZitadelAudience|string $audience): ZitadelAccessToken
    {
        $now = $this->now();

        return new ZitadelAccessToken($this->sign([
            ...$this->claims($user, $now),
            ...($user->service ? ['client_id' => $user->id->value] : []),
            'aud' => $audience instanceof ZitadelAudience ? $audience->value : $audience,
        ], $now));
    }

    /** A logged-in session of the user, without a login. */
    private function session(ZitadelFakeUser $user): ZitadelUserSession
    {
        $now = $this->now();

        return new ZitadelUserSession(
            id: new ZitadelSessionId('session-' . $user->id->value),
            userId: $user->id,
            tokens: new ZitadelTokenSet($this->token($user, $this->issuer->value), $now + 300, scopes: $user->scopes),
            createdAt: $now,
            lastUsed: $now,
            clock: $this->clock ?? new SystemClock(),
            team: $user->team,
            authTime: $now,
            acr: $user->mfa ? 'mfa' : 'pwd',
            amr: $user->mfa ? ['pwd', 'mfa'] : ['pwd'],
            claims: new ZitadelClaims($this->claims($user, $now)),
        );
    }

    /** @return array<string, mixed> claims in the form of Nextgen and of ZITADEL v4 */
    private function claims(ZitadelFakeUser $user, int $now): array
    {
        $team = $user->team->value ?? 'team-1';
        $roles = [];
        foreach ($user->roles as $role) {
            $roles[$role->value] = [$team => $team];
        }
        $scopes = implode(' ', array_map(static fn(ZitadelScope $s): string => $s->value, $user->scopes));

        return [
            'sub' => $user->id->value,
            ...($user->service ? [] : ['auth_time' => $now, 'acr' => $user->mfa ? 'mfa' : 'pwd', 'amr' => $user->mfa ? ['pwd', 'mfa'] : ['pwd']]),
            ...($user->team === null ? [] : ['team_id' => $user->team->value, 'urn:zitadel:iam:user:resourceowner:id' => $user->team->value]),
            ...($roles === [] ? [] : ['roles' => array_keys($roles)]),
            ...($roles === [] ? [] : ['urn:zitadel:iam:org:project:roles' => $roles]),
            ...($scopes === '' ? [] : ['scope' => $scopes]),
        ];
    }

    private function now(): int
    {
        return $this->clock?->now()->getTimestamp() ?? time();
    }

    /**
     * The form fields of the last request.
     *
     * @return array<array-key, mixed>
     */
    public function lastForm(): array
    {
        $request = array_last($this->requests) ?? throw new \LogicException('No request was sent.');
        parse_str((string) $request->getBody(), $form);

        return $form;
    }

    #[\Override]
    public function sendRequest(RequestInterface $request): ResponseInterface
    {
        $this->requests[] = $request;
        $path = $request->getUri()->getPath();
        [$status, $body] = $this->answers[$path] ?? match ($path) {
            '/.well-known/openid-configuration' => [200, $this->metadata()],
            '/keys' => [200, ['keys' => [[...$this->signer->publicKey()->toJwk(), 'use' => 'sig']]]],
            '/revoke' => [200, []],
            default => [404, []],
        };

        return $this->responses->createResponse($status)
            ->withBody($this->streams->createStream(json_encode((object) $body, JSON_THROW_ON_ERROR)));
    }

    /** @return array<string, mixed> */
    private function metadata(): array
    {
        $base = $this->issuer->value;

        return [
            'issuer' => $base,
            'authorization_endpoint' => $base . '/authorize',
            'token_endpoint' => $base . '/token',
            'jwks_uri' => $base . '/keys',
            'introspection_endpoint' => $base . '/introspect',
            'revocation_endpoint' => $base . '/revoke',
            'end_session_endpoint' => $base . '/logout',
        ];
    }
}
