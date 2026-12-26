<?php

declare(strict_types=1);

namespace Zitadel\Auth\Spec;

/**
 * Starts the mock server with Docker and removes it when the run ends.
 */
final class MockServer
{
    private const string IMAGE = 'ghcr.io/zitadel/mock-oauth2-server:8.1.0-zitadel.5';

    private static string $url = '';

    private static string $clientKey = '';

    public static function url(): string
    {
        return self::$url !== '' ? self::$url : throw new \RuntimeException('The mock server has not started.');
    }

    /** The private key of the client `signed-client`, in PEM form. */
    public static function clientKey(): string
    {
        return self::$clientKey;
    }

    /** A new private key that the mock server does not know, in PEM form. */
    public static function unknownKey(): string
    {
        return self::pem(self::newKey());
    }

    public static function start(): void
    {
        $key = self::newKey();
        self::$clientKey = self::pem($key);
        $container = self::run([
            'docker', 'run', '--detach', '--rm', '--label', 'zitadel-auth-php-spec', '--publish', '127.0.0.1::8080',
            '--env', 'JSON_CONFIG_PATH=/config.json', '--volume', self::settings($key) . ':/config.json:ro', self::IMAGE,
        ]);
        register_shutdown_function(static function () use ($container): void {
            self::run(['docker', 'rm', '--force', $container]);
        });
        $server = 'http://' . explode("\n", self::run(['docker', 'port', $container, '8080/tcp']))[0];
        for ($attempt = 0; $attempt < 240; $attempt++) {
            if (@file_get_contents($server . '/zitadel/.well-known/openid-configuration') !== false) {
                self::$url = $server;

                return;
            }
            usleep(500_000);
        }
        throw new \RuntimeException('The mock server did not answer.');
    }

    private static function newKey(): \OpenSSLAsymmetricKey
    {
        $key = openssl_pkey_new(['private_key_type' => OPENSSL_KEYTYPE_RSA, 'private_key_bits' => 2048]);

        return $key !== false ? $key : throw new \RuntimeException('OpenSSL cannot make a key.');
    }

    private static function pem(\OpenSSLAsymmetricKey $key): string
    {
        $pem = '';

        return openssl_pkey_export($key, $pem) && is_string($pem) ? $pem : throw new \RuntimeException('OpenSSL cannot export a key.');
    }

    /** @param list<string> $command */
    private static function run(array $command): string
    {
        $process = proc_open($command, [1 => ['pipe', 'w'], 2 => ['pipe', 'w']], $pipes);
        if (!is_resource($process)) {
            throw new \RuntimeException('The command did not start.');
        }
        $out = (string) stream_get_contents($pipes[1]);
        $error = (string) stream_get_contents($pipes[2]);
        if (proc_close($process) !== 0) {
            throw new \RuntimeException(implode(' ', $command) . ': ' . $error);
        }

        return trim($out);
    }

    private static function settings(\OpenSSLAsymmetricKey $key): string
    {
        $source = (string) file_get_contents(__DIR__ . '/../../auth-testdata/navikt/config.json');
        $config = json_decode($source, false, 32, JSON_THROW_ON_ERROR);
        $details = openssl_pkey_get_details($key);
        $rsa = is_array($details) ? ($details['rsa'] ?? null) : null;
        if (!$config instanceof \stdClass || !is_array($config->tokenCallbacks) || !is_array($rsa)) {
            throw new \RuntimeException('The settings of the mock server cannot be built.');
        }
        array_push($config->tokenCallbacks, ...self::issuers());
        $encode = static fn(mixed $v): string => is_string($v) ? rtrim(strtr(base64_encode($v), '+/', '-_'), '=') : '';
        $config->authorizationResponseIssuer = true;
        $config->clientIdMetadataDocument = true;
        $config->clientAssertionKeys = ['signed-client' => ['keys' => [
            ['kty' => 'RSA', 'kid' => 'spec-key', 'use' => 'sig', 'n' => $encode($rsa['n'] ?? null), 'e' => $encode($rsa['e'] ?? null)],
        ]]];
        $config->authzen = ['defaultDecision' => false, 'rules' => [
            [
                'subject' => ['type' => 'identity', 'id' => 'ada'],
                'action' => ['name' => 'read'],
                'resource' => ['type' => 'document', 'id' => '42'],
                'decision' => true,
            ],
            [
                'action' => ['name' => 'tools/call'],
                'resource' => ['type' => 'tool', 'id' => 'allowed'],
                'decision' => true,
            ],
        ]];
        $path = dirname(__DIR__) . '/build/spec-mock-config.json';
        if (!is_dir(dirname($path))) {
            mkdir(dirname($path), 0o755, true);
        }
        file_put_contents($path, json_encode($config, JSON_THROW_ON_ERROR));

        return $path;
    }

    /** @return list<array<string, mixed>> */
    private static function issuers(): array
    {
        $person = ['sub' => 'ada', 'aud' => ['https://orders.example.com', 'test-client'], 'amr' => ['pwd']];
        $team = static fn(string $id): array => [
            'urn:zitadel:iam:user:resourceowner:id' => $id,
            'urn:zitadel:iam:org:project:roles' => ['admin' => [$id => $id . '.example.com']],
        ];
        $events = ['events' => ['http://schemas.openid.net/event/backchannel-logout' => new \stdClass()]];
        $logout = static fn(array $claims): array => [
            'requestParam' => 'scope', 'match' => 'logout', 'typeHeader' => 'logout+jwt',
            'claims' => [...$claims, 'aud' => ['test-client'], ...$events],
        ];
        $issuer = static fn(string $id, array $claims, array $mappings = []): array => [
            'issuerId' => $id,
            'tokenExpiry' => 3600,
            'requestMappings' => [...$mappings, [
                'requestParam' => 'grant_type', 'match' => '*', 'typeHeader' => 'at+jwt', 'claims' => $claims,
            ]],
        ];

        return [
            $issuer('logout', ['sub' => 'ada', 'aud' => ['test-client']], [$logout(['sub' => 'ada'])]),
            $issuer('sid', [...$person, 'sid' => 'server-1'], [$logout(['sid' => 'server-1'])]),
            $issuer('mfa', [...$person, 'amr' => ['pwd', 'mfa'], 'acr' => 'mfa', 'auth_time' => time()]),
            $issuer('old', [...$person, 'auth_time' => time() - 7200]),
            $issuer('actor', [...$person, 'act' => ['sub' => 'support']]),
            $issuer('scoped', [...$person, 'scope' => 'orders:read']),
            $issuer('jobs', ['sub' => 'test-client', 'aud' => '${resource}']),
            $issuer('mcp', ['sub' => 'ada', 'aud' => ['https://mcp.example.com/mcp', 'test-client'], 'amr' => ['pwd']]),
        ];
    }
}
