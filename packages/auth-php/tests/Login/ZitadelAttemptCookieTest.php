<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Login;

use Nyholm\Psr7\ServerRequest;
use Zitadel\Auth\Credential\ZitadelSealer;
use Zitadel\Auth\Credential\ZitadelSecret;
use Zitadel\Auth\Login\ZitadelAttemptCookie;
use Zitadel\Auth\Login\ZitadelLoginAttempt;
use Zitadel\Auth\Testkit\ZitadelFixedClock;
use Zitadel\Auth\Tests\AuthTestCase;
use Zitadel\Auth\Tests\Vectors;

final class ZitadelAttemptCookieTest extends AuthTestCase
{
    public function testKeepsFiveAttemptsForTenMinutes(): void
    {
        $cookie = new ZitadelAttemptCookie(new ZitadelSealer([new ZitadelSecret(str_repeat('k', 32))]), $this->clock);
        $now = $this->clock->now()->getTimestamp();
        $attempts = array_map(static fn(int $i): ZitadelLoginAttempt => new ZitadelLoginAttempt("s{$i}", 'n', 'v', '/', $now), range(1, 7));
        $written = $cookie->write($attempts);
        $request = $this->request([$written]);

        self::assertSame('__Host-zitadel-attempt', $written->name);
        self::assertSame(['s3', 's4', 's5', 's6', 's7'], array_column($cookie->read($request), 'state'));
        $this->clock->advance(600);
        self::assertSame([], $cookie->read($request));
        self::assertSame(0, $cookie->write([])->maxAge);
    }

    public function testReadsTheAttemptsOfEveryLibrary(): void
    {
        foreach (['cookie', 'resources'] as $name) {
            $file = Vectors::file($name);
            $secret = new ZitadelSecret(Vectors::text($file['secret']));
            foreach (Vectors::cases($name, 'payloads') as [$case]) {
                if ($case['purpose'] !== 'attempt') {
                    continue;
                }
                $clock = new ZitadelFixedClock(new \DateTimeImmutable('@' . Vectors::number($case['now'])));
                $cookie = new ZitadelAttemptCookie(new ZitadelSealer([$secret]), $clock);
                $request = new ServerRequest('GET', 'https://app.example.com/')->withCookieParams([$cookie->name => Vectors::text($case['sealed'])]);
                $attempts = $cookie->read($request);

                self::assertEquals(
                    json_decode(json_encode($case['json'], JSON_THROW_ON_ERROR), true),
                    array_map(static fn(ZitadelLoginAttempt $a): array => $a->toArray(), $attempts),
                    $name,
                );
            }
        }
    }
}
