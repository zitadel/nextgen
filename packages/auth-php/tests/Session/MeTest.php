<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Session;

use Psr\Http\Message\ResponseInterface;
use Zitadel\Auth\Failure\ZitadelServerRefusedException;
use Zitadel\Auth\Failure\ZitadelServerUnavailableException;
use Zitadel\Auth\Session\ZitadelMe;
use Zitadel\Auth\Tests\AuthTestCase;
use Zitadel\Auth\Tests\HostedFixture;

final class MeTest extends AuthTestCase
{
    use HostedFixture;
    private const array ME_READS = [
        'profile' => '/api/v1/projects/abc/users/me',
        'userSchema' => '/api/v1/projects/abc/users/me/schema',
        'sessionDetails' => '/api/v1/projects/abc/sessions/me',
        'sessions' => '/api/v1/projects/abc/users/me/sessions',
        'passkeys' => '/api/v1/projects/abc/users/me/passkeys',
        'identityLinks' => '/api/v1/projects/abc/users/me/identity_links',
        'consents' => '/api/v1/projects/abc/users/me/consents',
        'passwordState' => '/api/v1/projects/abc/users/me/password',
        'accessTokens' => '/api/v1/platform/users/me/personal_access_tokens',
        'teams' => '/api/v1/projects/abc/users/me/teams',
    ];

    public function testMeNeedsASession(): void
    {
        self::assertNull($this->source()->me(null));
    }

    public function testMeReadVectors(): void
    {
        $me = $this->me();
        $reads = [
            'profile' => $me->profile(...),
            'userSchema' => $me->userSchema(...),
            'sessionDetails' => $me->sessionDetails(...),
            'sessions' => $me->sessions(...),
            'passkeys' => $me->passkeys(...),
            'identityLinks' => $me->identityLinks(...),
            'consents' => $me->consents(...),
            'passwordState' => $me->passwordState(...),
            'accessTokens' => $me->accessTokens(...),
            'teams' => $me->teams(...),
        ];
        foreach (self::ME_READS as $name => $path) {
            $reads[$name]();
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
        foreach ([
            401 => ZitadelServerRefusedException::class,
            403 => ZitadelServerRefusedException::class,
            500 => ZitadelServerUnavailableException::class,
            502 => ZitadelServerUnavailableException::class,
        ] as $status => $want) {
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
