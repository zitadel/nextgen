<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests;

use Nyholm\Psr7\Factory\Psr17Factory;
use Nyholm\Psr7\ServerRequest;
use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Config\ZitadelAuthConfig;
use Zitadel\Auth\Config\ZitadelLifetime;
use Zitadel\Auth\Credential\ZitadelSecret;
use Zitadel\Auth\Identifier\ZitadelClientId;
use Zitadel\Auth\Identifier\ZitadelIssuer;
use Zitadel\Auth\Port\ZitadelHttpClient;
use Zitadel\Auth\Port\ZitadelMemoryCache;
use Zitadel\Auth\Session\ZitadelCookie;
use Zitadel\Auth\Testkit\ZitadelFakeIssuer;
use Zitadel\Auth\Testkit\ZitadelFixedClock;
use Zitadel\Auth\ZitadelAuth;
use Zitadel\Auth\ZitadelAuthOptions;

/**
 * The shared fixture: an application that talks to a login server in memory.
 */
abstract class AuthTestCase extends TestCase
{
    protected const string CLIENT = 'app';

    protected ZitadelFixedClock $clock;
    protected ZitadelFakeIssuer $issuer;
    protected ZitadelMemoryCache $cache;
    protected Psr17Factory $factory;

    #[\Override]
    protected function setUp(): void
    {
        $this->clock = new ZitadelFixedClock();
        $this->factory = new Psr17Factory();
        $this->issuer = new ZitadelFakeIssuer($this->factory, $this->factory);
        $this->cache = new ZitadelMemoryCache(clock: $this->clock);
    }

    protected function http(): ZitadelHttpClient
    {
        return ZitadelHttpClient::from($this->issuer, $this->factory);
    }

    protected function otherIssuer(): ZitadelFakeIssuer
    {
        return new ZitadelFakeIssuer($this->factory, $this->factory, 'https://other.example.com', $this->clock);
    }

    protected function authOf(ZitadelFakeIssuer $issuer): ZitadelAuth
    {
        return new ZitadelAuth(
            $this->config($issuer->issuer),
            ZitadelHttpClient::from($issuer, $this->factory),
            $this->cache,
            new ZitadelAuthOptions(clock: $this->clock),
        );
    }

    protected function config(?ZitadelIssuer $issuer = null): ZitadelAuthConfig
    {
        return new ZitadelAuthConfig(
            $issuer ?? $this->issuer->issuer,
            new ZitadelClientId(self::CLIENT),
            new ZitadelSecret('client-secret'),
            'https://app.example.com/auth/callback',
            [new ZitadelSecret(str_repeat('k', 32))],
            new ZitadelLifetime(new \DateInterval('PT1H'), new \DateInterval('PT8H')),
        );
    }

    protected function auth(?ZitadelAuthOptions $options = null): ZitadelAuth
    {
        return new ZitadelAuth(
            $this->config(),
            $this->http(),
            $this->cache,
            $options ?? new ZitadelAuthOptions(clock: $this->clock),
        );
    }

    /**
     * A request that carries the cookies that were set.
     *
     * @param list<ZitadelCookie> $cookies
     * @param array<string, string> $query
     */
    protected function request(
        array $cookies = [],
        array $query = [],
        string $method = 'GET',
        string $path = '/',
    ): ServerRequest {
        $jar = [];
        foreach ($cookies as $cookie) {
            if ($cookie->maxAge === null || $cookie->maxAge > 0) {
                $jar[$cookie->name] = $cookie->value;
            }
        }

        return new ServerRequest($method, 'https://app.example.com' . $path)
            ->withCookieParams($jar)
            ->withQueryParams($query);
    }

    /**
     * The cache lookups that the job counts, such as `keys:miss`.
     *
     * @return array<string, int|float>
     */
    protected function lookups(\Closure $job): array
    {
        $exporter = new \OpenTelemetry\SDK\Metrics\MetricExporter\InMemoryExporter();
        $reader = new \OpenTelemetry\SDK\Metrics\MetricReader\ExportingReader($exporter);
        $provider = \OpenTelemetry\SDK\Metrics\MeterProvider::builder()->addReader($reader)->build();
        $scope = \OpenTelemetry\API\Instrumentation\Configurator::create()->withMeterProvider($provider)->activate();
        try {
            $job();
            $reader->collect();
        } finally {
            $scope->detach();
        }
        $counts = [];
        foreach ($exporter->collect() as $metric) {
            if ($metric->name !== 'zitadel.auth.cache.lookups' || !$metric->data instanceof \OpenTelemetry\SDK\Metrics\Data\Sum) {
                continue;
            }
            foreach ($metric->data->dataPoints as $point) {
                $kind = $point->attributes->get('zitadel.cache.kind');
                $result = $point->attributes->get('zitadel.cache.result');
                self::assertIsString($kind);
                self::assertIsString($result);
                $counts[$kind . ':' . $result] = $point->value;
            }
        }

        return $counts;
    }

    /**
     * Runs one whole login.
     *
     * @param array<string, mixed> $claims claims of the ID token
     */
    protected function logIn(ZitadelAuth $auth, array $claims = [], ?string $returnTo = null, ?\Zitadel\Auth\Login\ZitadelLoginStartOptions $options = null): \Zitadel\Auth\Login\ZitadelLoginResult
    {
        $redirect = $auth->login->start($options ?? new \Zitadel\Auth\Login\ZitadelLoginStartOptions($returnTo));
        parse_str((string) $redirect->location->getRawQuery(), $query);
        $state = $query['state'] ?? null;
        $nonce = $query['nonce'] ?? null;
        self::assertIsString($state);
        $now = $this->clock->now()->getTimestamp();
        $this->issuer->answer('/token', [
            'access_token' => 'access-1',
            'refresh_token' => 'refresh-1',
            'token_type' => 'Bearer',
            'expires_in' => 300,
            'id_token' => $this->issuer->sign(
                [...['aud' => self::CLIENT, 'sub' => 'user-1', 'sid' => 'sid-1', 'nonce' => $nonce], ...$claims],
                $now,
                'JWT',
            ),
        ]);

        return $auth->login->finish($this->request($redirect->cookies, ['code' => 'c', 'state' => $state]));
    }
}
