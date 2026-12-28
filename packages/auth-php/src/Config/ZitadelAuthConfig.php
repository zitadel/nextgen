<?php

declare(strict_types=1);

namespace Zitadel\Auth\Config;

use Zitadel\Auth\Credential\ZitadelSecret;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Identifier\ZitadelClientId;
use Zitadel\Auth\Identifier\ZitadelIssuer;
use Zitadel\Auth\Identifier\ZitadelProjectId;
use Zitadel\Auth\Identifier\ZitadelScope;
use Zitadel\Auth\Internal\Address;

/**
 * All settings, checked when they are built.
 *
 * `redirectUrl`, `secrets` and `lifetime` belong to web login: each of them without the others
 * is refused. A project ID without a client ID selects the hosted mode, in which the
 * login runs in the web components of ZITADEL and `issuer` is the address of the server.
 */
final readonly class ZitadelAuthConfig
{
    /** The login page of the application in hosted mode. */
    public const string DEFAULT_LOGIN_PATH = '/login';

    /** The time limit of a call of the hosted mode, in seconds. */
    public const int DEFAULT_PROXY_TIMEOUT = 5;

    public ZitadelIssuer $issuer;

    public ?\Uri\Rfc3986\Uri $redirectUrl;

    public \DateInterval $leeway;

    public string $loginPath;

    public ZitadelSignInOptions $signIn;

    public \DateInterval $proxyTimeout;

    /**
     * @param list<ZitadelSecret> $secrets the first one encrypts, every one can decrypt
     * @param list<ZitadelScope> $scopes scopes of every login; `offline_access` when empty
     * @param string $defaultReturnTo the page after login and logout, a path of this site
     * @param \DateInterval|null $leeway the accepted clock difference, at most 5 minutes, 60 seconds by default
     * @param string $loginPath the login page of the application in hosted mode
     * @param ZitadelSignInOptions|null $signIn goes on the login page of each redirect of a guard
     * @param bool $trustForwardedHeaders reads X-Forwarded-Host, -Proto and -For; only behind a
     *                                    proxy that writes them
     * @param \DateInterval|null $proxyTimeout the time limit of a call of the hosted mode, 5 seconds by
     *                                         default. The PSR-18 client applies it.
     * @throws ZitadelConfigInvalidException when a value is wrong or missing. Protecting an API or an
     *                                       MCP server needs no client; login, logout and the service tokens do.
     */
    public function __construct(
        ZitadelIssuer|string $issuer,
        public ?ZitadelClientId $clientId = null,
        public ?ZitadelSecret $clientSecret = null,
        \Uri\Rfc3986\Uri|string|null $redirectUrl = null,
        public array $secrets = [],
        public ?ZitadelLifetime $lifetime = null,
        public array $scopes = [],
        public string $defaultReturnTo = '/',
        ?\DateInterval $leeway = null,
        public ?ZitadelProjectId $projectId = null,
        public ?ZitadelSecret $projectSecret = null,
        string $loginPath = self::DEFAULT_LOGIN_PATH,
        ?ZitadelSignInOptions $signIn = null,
        public bool $trustForwardedHeaders = false,
        ?\DateInterval $proxyTimeout = null,
    ) {
        if ($this->hosted() && $projectSecret === null) {
            throw new ZitadelConfigInvalidException('projectSecret', 'is required for the hosted login');
        }
        $this->loginPath = $loginPath === '' ? self::DEFAULT_LOGIN_PATH : $loginPath;
        if (self::parseLocalPath($this->loginPath) === null) {
            throw new ZitadelConfigInvalidException('loginPath', 'must be a path of this site');
        }
        $this->signIn = $signIn ?? new ZitadelSignInOptions();
        $this->proxyTimeout = $proxyTimeout ?? new \DateInterval('PT' . self::DEFAULT_PROXY_TIMEOUT . 'S');
        if (new \DateTimeImmutable('@0')->add($this->proxyTimeout)->getTimestamp() <= 0) {
            throw new ZitadelConfigInvalidException('proxyTimeout', 'must be positive');
        }
        $this->leeway = $leeway ?? new \DateInterval('PT60S');
        if ($this->leewaySeconds() < 0) {
            throw new ZitadelConfigInvalidException('leeway', 'must not be negative');
        }
        if ($this->leewaySeconds() > 300) {
            throw new ZitadelConfigInvalidException('leeway', 'must be at most 5 minutes');
        }
        if (!str_starts_with($defaultReturnTo, '/') || str_starts_with($defaultReturnTo, '//') || str_contains($defaultReturnTo, '\\')) {
            throw new ZitadelConfigInvalidException('defaultReturnTo', 'must be a path of this site');
        }
        $this->issuer = is_string($issuer) ? new ZitadelIssuer($issuer) : $issuer;
        $this->redirectUrl = $redirectUrl === null ? null : self::redirect($redirectUrl);
        if ($clientId === null && !$this->hosted() && $clientSecret !== null) {
            throw new ZitadelConfigInvalidException('clientSecret', 'needs a clientId');
        }
        if ($clientId === null && !$this->hosted() && $this->redirectUrl !== null) {
            throw new ZitadelConfigInvalidException('clientId', 'is required for web login');
        }
        if ($this->redirectUrl === null && !$this->hosted() && ($secrets !== [] || $lifetime !== null)) {
            throw new ZitadelConfigInvalidException('redirectUrl', 'is required for web login');
        }
        if ($this->redirectUrl !== null && $secrets === [] && !$this->hosted()) {
            throw new ZitadelConfigInvalidException('secrets', 'is required for web login');
        }
        if ($this->redirectUrl !== null && $lifetime === null && !$this->hosted()) {
            throw new ZitadelConfigInvalidException('lifetime', 'is required for web login');
        }
    }

    /** True when the settings are those of the hosted mode. */
    public function hosted(): bool
    {
        return $this->clientId === null && $this->projectId !== null;
    }

    /**
     * Accepts a path of this site, with or without a query: it starts with one slash and has no
     * backslash, control character, empty segment or dot segment. Returns it as it is, else null.
     */
    public static function parseLocalPath(string $value): ?string
    {
        if (
            !str_starts_with($value, '/') || str_starts_with($value, '//') || preg_match('//u', $value) !== 1
            || preg_match('/[\x00-\x1F\x7F\\\\]/', $value) === 1
        ) {
            return null;
        }
        $segments = explode('/', substr(explode('?', explode('#', $value, 2)[0], 2)[0], 1));
        foreach ($segments as $i => $segment) {
            $segment = str_replace('%2e', '.', strtolower($segment));
            if ($segment === '.' || $segment === '..' || ($segment === '' && $i !== count($segments) - 1)) {
                return null;
            }
        }

        return $value;
    }

    public function leewaySeconds(): int
    {
        return new \DateTimeImmutable('@0')->add($this->leeway)->getTimestamp();
    }

    /**
     * Reads the `ZITADEL_*` variables, such as from `getenv()`. A refusal names the variable.
     *
     * @param array<string, string> $env
     * @param list<ZitadelScope> $scopes
     * @throws ZitadelConfigInvalidException when a variable is wrong or missing
     */
    public static function fromEnv(
        #[\SensitiveParameter]
        array $env,
        array $scopes = [],
        string $defaultReturnTo = '/',
        ?\DateInterval $leeway = null,
        string $loginPath = self::DEFAULT_LOGIN_PATH,
        ?ZitadelSignInOptions $signIn = null,
        bool $trustForwardedHeaders = false,
        ?\DateInterval $proxyTimeout = null,
    ): self {
        // Without a client ID, a project ID selects the hosted mode, which reads no OIDC setting.
        if (($env['ZITADEL_CLIENT_ID'] ?? '') === '' && ($env['ZITADEL_PROJECT_ID'] ?? '') !== '') {
            return new self(
                self::required($env, 'ZITADEL_URL'),
                defaultReturnTo: $defaultReturnTo,
                leeway: $leeway,
                projectId: new ZitadelProjectId($env['ZITADEL_PROJECT_ID']),
                projectSecret: new ZitadelSecret(self::required($env, 'ZITADEL_PROJECT_SECRET')),
                loginPath: $loginPath,
                signIn: $signIn,
                trustForwardedHeaders: $trustForwardedHeaders,
                proxyTimeout: $proxyTimeout,
            );
        }
        $issuer = self::required($env, 'ZITADEL_ISSUER');
        $web = ['ZITADEL_REDIRECT_URL', 'ZITADEL_SECRET', 'ZITADEL_SESSION_IDLE', 'ZITADEL_SESSION_MAX'];
        // Protecting an API needs no client, so the client is read only when it is set or web login needs it.
        $clientId = isset($env['ZITADEL_CLIENT_ID']) || array_intersect_key($env, array_flip($web)) !== []
            ? new ZitadelClientId(self::required($env, 'ZITADEL_CLIENT_ID'))
            : null;
        // A set but empty secret must not turn the application into a public client.
        $clientSecret = isset($env['ZITADEL_CLIENT_SECRET'])
            ? new ZitadelSecret(self::required($env, 'ZITADEL_CLIENT_SECRET'))
            : null;

        if (array_intersect_key($env, array_flip($web)) === []) {
            return new self(
                $issuer,
                $clientId,
                $clientSecret,
                scopes: $scopes,
                defaultReturnTo: $defaultReturnTo,
                leeway: $leeway,
                loginPath: $loginPath,
                signIn: $signIn,
                trustForwardedHeaders: $trustForwardedHeaders,
                proxyTimeout: $proxyTimeout,
            );
        }

        $redirectUrl = self::required($env, 'ZITADEL_REDIRECT_URL');
        $secrets = [];
        foreach (explode(',', self::required($env, 'ZITADEL_SECRET')) as $secret) {
            if (trim($secret) === '') {
                throw new ZitadelConfigInvalidException('ZITADEL_SECRET', 'holds an empty secret');
            }
            $secrets[] = new ZitadelSecret(trim($secret));
        }
        $lifetime = new ZitadelLifetime(
            self::seconds($env, 'ZITADEL_SESSION_IDLE'),
            self::seconds($env, 'ZITADEL_SESSION_MAX'),
        );

        return new self(
            $issuer,
            $clientId,
            $clientSecret,
            $redirectUrl,
            $secrets,
            $lifetime,
            $scopes,
            $defaultReturnTo,
            $leeway,
            loginPath: $loginPath,
            signIn: $signIn,
            trustForwardedHeaders: $trustForwardedHeaders,
            proxyTimeout: $proxyTimeout,
        );
    }

    private static function redirect(\Uri\Rfc3986\Uri|string $value): \Uri\Rfc3986\Uri
    {
        $uri = is_string($value) ? \Uri\Rfc3986\Uri::parse($value) : $value;
        $host = $uri?->getHost();
        $loopback = $host !== null && Address::isLoopback($host);
        if (
            $uri === null || $host === null || $host === '' || $uri->getRawFragment() !== null
            || ($uri->getScheme() !== 'https' && !($uri->getScheme() === 'http' && $loopback))
        ) {
            throw new ZitadelConfigInvalidException('redirectUrl', 'must be an https address without a fragment');
        }

        return $uri;
    }

    /** @param array<string, string> $env */
    private static function required(#[\SensitiveParameter] array $env, string $name): string
    {
        $value = $env[$name] ?? '';
        if ($value === '') {
            throw new ZitadelConfigInvalidException($name, 'is missing or empty');
        }

        return $value;
    }

    /** @param array<string, string> $env */
    private static function seconds(#[\SensitiveParameter] array $env, string $name): \DateInterval
    {
        $value = self::required($env, $name);
        if (preg_match('/^[1-9][0-9]{0,9}$/D', $value) !== 1) {
            throw new ZitadelConfigInvalidException($name, 'must be a positive number of whole seconds');
        }

        return new \DateInterval('PT' . $value . 'S');
    }
}
