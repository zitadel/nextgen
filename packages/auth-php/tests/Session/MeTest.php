<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Session;

use PHPUnit\Framework\Attributes\DataProvider;
use Psr\Http\Message\ResponseInterface;
use Zitadel\Auth\Failure\ZitadelServerRefusedException;
use Zitadel\Auth\Failure\ZitadelServerUnavailableException;
use Zitadel\Auth\Session\ZitadelMe;
use Zitadel\Auth\Tests\AuthTestCase;
use Zitadel\Auth\Tests\HostedFixture;

final class MeTest extends AuthTestCase
{
    use HostedFixture;
    public function testHasNoReadsWithoutOne(): void
    {
        self::assertNull($this->source()->me(null));
    }

    /** @return iterable<string, array{string, string}> */
    public static function readVectors(): iterable
    {
        yield 'reads profile' => ['profile', '/api/v1/projects/abc/users/me'];
        yield 'reads userSchema' => ['userSchema', '/api/v1/projects/abc/users/me/schema'];
        yield 'reads sessionDetails' => ['sessionDetails', '/api/v1/projects/abc/sessions/me'];
        yield 'reads sessions' => ['sessions', '/api/v1/projects/abc/users/me/sessions'];
        yield 'reads passkeys' => ['passkeys', '/api/v1/projects/abc/users/me/passkeys'];
        yield 'reads identityLinks' => ['identityLinks', '/api/v1/projects/abc/users/me/identity_links'];
        yield 'reads consents' => ['consents', '/api/v1/projects/abc/users/me/consents'];
        yield 'reads passwordState' => ['passwordState', '/api/v1/projects/abc/users/me/password'];
        yield 'reads accessTokens' => ['accessTokens', '/api/v1/platform/users/me/personal_access_tokens'];
        yield 'reads teams' => ['teams', '/api/v1/projects/abc/users/me/teams'];
    }

    #[DataProvider('readVectors')]
    public function testReadsEachVector(string $name, string $path): void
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
        $reads[$name]();

        self::assertSame($path, $this->sent()->getUri()->getPath());
        self::assertSame(self::SHARED . '=live', $this->sent()->getHeaderLine('Cookie'));
    }

    public function testNamesTheOtherProjectInThePath(): void
    {
        $this->me()->sessions(['project_id' => 'other', 'limit' => '2']);

        self::assertSame('/api/v1/projects/other/users/me/sessions', $this->sent()->getUri()->getPath());
        self::assertSame('limit=2', $this->sent()->getUri()->getQuery());
    }

    /** @return iterable<string, array{int, class-string}> */
    public static function refusedStatuses(): iterable
    {
        yield 'maps 401 to server_refused' => [401, ZitadelServerRefusedException::class];
        yield 'maps 403 to server_refused' => [403, ZitadelServerRefusedException::class];
        yield 'maps 500 to server_unavailable' => [500, ZitadelServerUnavailableException::class];
        yield 'maps 502 to server_unavailable' => [502, ZitadelServerUnavailableException::class];
    }

    /** @param class-string<ZitadelServerRefusedException|ZitadelServerUnavailableException> $want */
    #[DataProvider('refusedStatuses')]
    public function testMeFailsWhenTheServerRefuses(int $status, string $want): void
    {
        $me = $this->me();
        $this->override = static fn(): ResponseInterface => self::json($status, ['code' => 'x']);
        try {
            self::fail('Read: ' . count($me->profile()));
        } catch (ZitadelServerRefusedException|ZitadelServerUnavailableException $e) {
            self::assertInstanceOf($want, $e);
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
