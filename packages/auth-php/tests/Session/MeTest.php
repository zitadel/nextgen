<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Session;

use Psr\Http\Message\ResponseInterface;
use Zitadel\Auth\Failure\ZitadelServerRefusedException;
use Zitadel\Auth\Failure\ZitadelServerUnavailableException;
use Zitadel\Auth\Internal\Json;
use Zitadel\Auth\Session\ZitadelMe;
use Zitadel\Auth\Tests\AuthTestCase;
use Zitadel\Auth\Tests\HostedFixture;
use Zitadel\Auth\Tests\Vectors;

final class MeTest extends AuthTestCase
{
    use HostedFixture;

    public function testMeNeedsASession(): void
    {
        self::assertNull($this->source()->me(null));
    }

    public function testMeReadVectors(): void
    {
        $me = $this->me();
        foreach (Json::map(Vectors::file('hosted')['meReads']) ?? [] as $name => $path) {
            match ($name) {
                'profile' => $me->profile(),
                'userSchema' => $me->userSchema(),
                'sessionDetails' => $me->sessionDetails(),
                'sessions' => $me->sessions(),
                'passkeys' => $me->passkeys(),
                'identityLinks' => $me->identityLinks(),
                'consents' => $me->consents(),
                'passwordState' => $me->passwordState(),
                'accessTokens' => $me->accessTokens(),
                'teams' => $me->teams(),
                default => self::fail('No method for ' . $name),
            };
            self::assertSame($path, $this->sent()->getUri()->getPath(), $name);
            self::assertSame(self::SHARED . '=live', $this->sent()->getHeaderLine('Cookie'));
        }
    }

    public function testMeSendsTheQueryAndTheNamedProject(): void
    {
        $this->me()->sessions(['project_id' => 'other', 'limit' => '2']);

        self::assertSame('/api/v1/projects/other/users/me/sessions', $this->sent()->getUri()->getPath());
        self::assertSame('limit=2', $this->sent()->getUri()->getQuery());
    }

    public function testMeFailsWhenTheServerRefuses(): void
    {
        $me = $this->me();
        foreach ([403 => ZitadelServerRefusedException::class, 500 => ZitadelServerUnavailableException::class] as $status => $want) {
            $this->override = static fn(): ResponseInterface => self::json($status, ['code' => 'x']);
            try {
                self::fail('Read: ' . count($me->profile()));
            } catch (ZitadelServerRefusedException|ZitadelServerUnavailableException $e) {
                self::assertInstanceOf($want, $e);
            }
        }
    }

    private function me(): ZitadelMe
    {
        $source = $this->source();
        $me = $source->me($source->load($this->browse('GET', '/', [self::OWN => 'live'])));
        self::assertNotNull($me);

        return $me;
    }
}
