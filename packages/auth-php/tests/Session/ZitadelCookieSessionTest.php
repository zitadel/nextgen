<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Session;

use Zitadel\Auth\Config\ZitadelLifetime;
use Zitadel\Auth\Credential\ZitadelSealer;
use Zitadel\Auth\Credential\ZitadelSecret;
use Zitadel\Auth\Internal\SessionCodec;
use Zitadel\Auth\Session\ZitadelCookie;
use Zitadel\Auth\Testkit\ZitadelFixedClock;
use Zitadel\Auth\Tests\AuthTestCase;
use Zitadel\Auth\Tests\Vectors;

final class ZitadelCookieSessionTest extends AuthTestCase
{
    public function testKeepsTheSessionInASealedCookie(): void
    {
        $auth = $this->auth();
        $result = $this->logIn($auth);
        $loaded = $auth->sessions->load($this->request($result->cookies));

        self::assertSame('user-1', $loaded?->userId->value);
        self::assertStringNotContainsString('access-1', implode('', array_map(static fn(ZitadelCookie $c): string => $c->value, $result->cookies)));
        self::assertNull($auth->sessions->load($this->request([new ZitadelCookie('__Host-zitadel-session', 'forged', 60)])));
    }

    public function testSplitsALargeSessionIntoChunksAndClearsThem(): void
    {
        $auth = $this->auth();
        $result = $this->logIn($auth, ['big' => str_repeat('x', 8000)]);
        $names = array_map(static fn(ZitadelCookie $c): string => $c->name, $result->cookies);
        self::assertContains('__Host-zitadel-session.3', $names);
        $loaded = $auth->sessions->load($this->request($result->cookies));

        self::assertSame('user-1', $loaded?->userId->value);
        $cleared = array_map(static fn(ZitadelCookie $c): int => $c->maxAge, $auth->sessions->end($loaded));
        self::assertSame([0], array_unique($cleared));
        self::assertGreaterThan(3, count($cleared));
    }

    public function testRefusesASessionThatDoesNotFit(): void
    {
        $this->expectException(\Zitadel\Auth\Failure\ZitadelSessionTooLargeException::class);

        $this->logIn($this->auth(), ['big' => str_repeat('x', 40_000)]);
    }

    public function testOpensTheSessionsOfEveryLibrary(): void
    {
        foreach (['cookie', 'resources'] as $name) {
            $file = Vectors::file($name);
            $sealer = new ZitadelSealer([new ZitadelSecret(Vectors::text($file['secret']))]);
            foreach (Vectors::cases($name, 'payloads') as [$case]) {
                if ($case['purpose'] !== 'session') {
                    continue;
                }
                $json = $sealer->open('session', Vectors::text($case['sealed']));
                $clock = new ZitadelFixedClock(new \DateTimeImmutable('@' . Vectors::number($case['now'])));
                $lifetime = new ZitadelLifetime(new \DateInterval('PT1H'), new \DateInterval('PT8H'));
                $session = SessionCodec::decode($json, $lifetime, $clock);
                self::assertNotNull($session, $name);

                self::assertEquals(json_decode($json), json_decode(SessionCodec::encode($session)), $name);
            }
        }
    }
}
