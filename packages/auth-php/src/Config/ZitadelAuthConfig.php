<?php

declare(strict_types=1);

namespace Zitadel\Auth\Config;

use Zitadel\Auth\Credential\ZitadelSecret;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Identifier\ZitadelClientId;
use Zitadel\Auth\Identifier\ZitadelIssuer;
use Zitadel\Auth\Identifier\ZitadelScope;
use Zitadel\Auth\Internal\Address;

/**
 * All settings, checked when they are built.
 *
 * `redirectUrl`, `secrets` and `lifetime` belong to web login: a redirect address without the
 * other two is refused.
 */
final readonly class ZitadelAuthConfig
{
    public ZitadelIssuer $issuer;

    public ?\Uri\Rfc3986\Uri $redirectUrl;

    public \DateInterval $leeway;

    /**
     * @param list<ZitadelSecret> $secrets the first one encrypts, every one can decrypt
     * @param list<ZitadelScope> $scopes scopes of every login; `offline_access` when empty
     * @param string $defaultReturnTo the page after login and logout, a path of this site
     * @param \DateInterval|null $leeway the accepted clock difference, 60 seconds by default
     * @throws ZitadelConfigInvalidException when a value is wrong or missing
     */
    public function __construct(
        ZitadelIssuer|string $issuer,
        public ZitadelClientId $clientId,
        public ?ZitadelSecret $clientSecret = null,
        \Uri\Rfc3986\Uri|string|null $redirectUrl = null,
        public array $secrets = [],
        public ?ZitadelLifetime $lifetime = null,
        public array $scopes = [],
        public string $defaultReturnTo = '/',
        ?\DateInterval $leeway = null,
    ) {
        $this->leeway = $leeway ?? new \DateInterval('PT60S');
        if ($this->leewaySeconds() < 0) {
            throw new ZitadelConfigInvalidException('leeway', 'must not be negative');
        }
        if (!str_starts_with($defaultReturnTo, '/') || str_starts_with($defaultReturnTo, '//') || str_contains($defaultReturnTo, '\\')) {
            throw new ZitadelConfigInvalidException('defaultReturnTo', 'must be a path of this site');
        }
        $this->issuer = is_string($issuer) ? new ZitadelIssuer($issuer) : $issuer;
        $this->redirectUrl = $redirectUrl === null ? null : self::redirect($redirectUrl);
        if ($this->redirectUrl !== null && $secrets === []) {
            throw new ZitadelConfigInvalidException('secrets', 'is required for web login');
        }
        if ($this->redirectUrl !== null && $lifetime === null) {
            throw new ZitadelConfigInvalidException('lifetime', 'is required for web login');
        }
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
    ): self {
        $issuer = self::required($env, 'ZITADEL_ISSUER');
        $clientId = self::required($env, 'ZITADEL_CLIENT_ID');
        // A set but empty secret must not turn the application into a public client.
        $clientSecret = isset($env['ZITADEL_CLIENT_SECRET'])
            ? new ZitadelSecret(self::required($env, 'ZITADEL_CLIENT_SECRET'))
            : null;

        $web = ['ZITADEL_REDIRECT_URL', 'ZITADEL_SECRET', 'ZITADEL_SESSION_IDLE', 'ZITADEL_SESSION_MAX'];
        if (array_intersect_key($env, array_flip($web)) === []) {
            return new self($issuer, new ZitadelClientId($clientId), $clientSecret, scopes: $scopes, defaultReturnTo: $defaultReturnTo, leeway: $leeway);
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
            new ZitadelClientId($clientId),
            $clientSecret,
            $redirectUrl,
            $secrets,
            $lifetime,
            $scopes,
            $defaultReturnTo,
            $leeway,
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
