<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Login;

use Zitadel\Auth\Config\ZitadelAuthConfig;
use Zitadel\Auth\Failure\ZitadelCallbackInvalidException;
use Zitadel\Auth\Failure\ZitadelLoginRequiredException;
use Zitadel\Auth\Identifier\ZitadelClientId;
use Zitadel\Auth\Login\ZitadelLoginStartOptions;
use Zitadel\Auth\Login\ZitadelLoopbackLogin;
use Zitadel\Auth\Tests\AuthTestCase;
use Zitadel\Auth\ZitadelAuth;
use Zitadel\Auth\ZitadelAuthOptions;

final class ZitadelLoopbackLoginTest extends AuthTestCase
{
    public function testExchangesTheCodeAsAPublicClient(): void
    {
        $open = function (\Uri\Rfc3986\Uri $address): void {
            parse_str((string) $address->getRawQuery(), $query);
            self::assertIsString($query['redirect_uri'] ?? null);
            self::assertIsString($query['state'] ?? null);
            self::assertIsString($query['nonce'] ?? null);
            $now = $this->clock->now()->getTimestamp();
            $this->issuer->answer('/token', [
                'access_token' => 'a',
                'token_type' => 'Bearer',
                'id_token' => $this->issuer->sign(['aud' => self::CLIENT, 'sub' => 'u', 'nonce' => $query['nonce']], $now, 'JWT'),
            ]);
            $this->answer($query['redirect_uri'], 'code=c&state=' . $query['state']);
        };

        $set = $this->loopback()->login($open, new ZitadelLoginStartOptions(), new \DateInterval('PT5S'));

        self::assertSame('a', $set->accessToken->reveal());
        self::assertArrayNotHasKey('client_secret', $this->issuer->lastForm());
    }

    public function testRefusesAnotherState(): void
    {
        $open = function (\Uri\Rfc3986\Uri $address): void {
            parse_str((string) $address->getRawQuery(), $query);
            self::assertIsString($query['redirect_uri'] ?? null);
            $this->answer($query['redirect_uri'], 'code=c&state=wrong');
        };
        $this->expectException(ZitadelCallbackInvalidException::class);

        $this->loopback()->login($open, new ZitadelLoginStartOptions(), new \DateInterval('PT5S'));
    }

    public function testGivesUpAfterTheTimeLimit(): void
    {
        $this->expectException(ZitadelLoginRequiredException::class);

        $this->loopback()->login(static function (): void {}, new ZitadelLoginStartOptions(), new \DateInterval('PT0S'));
    }

    private function loopback(): ZitadelLoopbackLogin
    {
        $config = new ZitadelAuthConfig($this->issuer->issuer, new ZitadelClientId(self::CLIENT));
        $auth = new ZitadelAuth($config, $this->http(), $this->cache, new ZitadelAuthOptions(clock: $this->clock));

        return new ZitadelLoopbackLogin($auth->login);
    }

    private function answer(string $redirectUrl, string $query): void
    {
        $port = parse_url($redirectUrl, PHP_URL_PORT);
        $socket = stream_socket_client('tcp://127.0.0.1:' . (int) $port);
        self::assertNotFalse($socket);
        fwrite($socket, "GET /callback?" . $query . " HTTP/1.1\r\nHost: 127.0.0.1\r\n\r\n");
        $this->sockets[] = $socket;
    }

    /** @var list<resource> */
    private array $sockets = [];

    #[\Override]
    protected function tearDown(): void
    {
        foreach ($this->sockets as $socket) {
            fclose($socket);
        }
    }
}
