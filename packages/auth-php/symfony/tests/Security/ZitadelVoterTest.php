<?php

declare(strict_types=1);

namespace Zitadel\Auth\Symfony\Tests\Security;

use PHPUnit\Framework\TestCase;
use Symfony\Component\HttpKernel\Exception\ServiceUnavailableHttpException;
use Symfony\Component\Security\Core\Authentication\Token\NullToken;
use Symfony\Component\Security\Core\Authentication\Token\TokenInterface;
use Symfony\Component\Security\Core\Authorization\Voter\VoterInterface;
use Symfony\Component\Security\Http\Authenticator\Passport\Badge\UserBadge;
use Symfony\Component\Security\Http\Authenticator\Passport\SelfValidatingPassport;
use Zitadel\Auth\Failure\ZitadelServerUnavailableException;
use Zitadel\Auth\Permission\ZitadelDeciderInterface;
use Zitadel\Auth\Permission\ZitadelObjectRef;
use Zitadel\Auth\Symfony\Security\ZitadelPermissions;
use Zitadel\Auth\Symfony\Security\ZitadelToken;
use Zitadel\Auth\Symfony\Security\ZitadelUser;
use Zitadel\Auth\Symfony\Security\ZitadelVoter;
use Zitadel\Auth\Symfony\Tests\Fixtures;
use Zitadel\Auth\Symfony\ZitadelAuthFactory;

final class ZitadelVoterTest extends TestCase
{
    public function testGrantsAndDenies(): void
    {
        $voter = new ZitadelVoter(new ZitadelPermissions(Fixtures::auth()));

        self::assertSame(VoterInterface::ACCESS_GRANTED, $voter->vote($this->token(), null, ['zitadel.role:admin']));
        self::assertSame(VoterInterface::ACCESS_DENIED, $voter->vote($this->token(), null, ['zitadel.role:owner']));
        self::assertSame(VoterInterface::ACCESS_DENIED, $voter->vote(new NullToken(), null, ['zitadel.role:admin']));
        self::assertSame(VoterInterface::ACCESS_ABSTAIN, $voter->vote($this->token(), null, ['ROLE_USER']));
    }

    public function testDoesNotAllowWhenTheDecisionPointFails(): void
    {
        $auth = ZitadelAuthFactory::create(
            Fixtures::SETTINGS,
            '/auth/callback',
            Fixtures::issuer(),
            new \Nyholm\Psr7\Factory\Psr17Factory(),
            new \Zitadel\Auth\Port\ZitadelMemoryCache(),
            new \Zitadel\Auth\Port\ZitadelFileLocker(),
            decider: new readonly class implements ZitadelDeciderInterface {
                #[\Override]
                public function decide(array $questions): array
                {
                    throw new ZitadelServerUnavailableException('The decision point is down.');
                }
            },
        );
        $this->expectException(ServiceUnavailableHttpException::class);

        new ZitadelVoter(new ZitadelPermissions($auth))
            ->vote($this->token(), new ZitadelObjectRef('order', '1'), ['zitadel.action:orders.refund']);
    }

    private function token(): TokenInterface
    {
        $principal = Fixtures::principal(['admin' => ['acme']]);
        $passport = new SelfValidatingPassport(new UserBadge('ada', static fn(): ZitadelUser => new ZitadelUser($principal)));
        $passport->setAttribute(ZitadelToken::PRINCIPAL, $principal);

        return ZitadelToken::fromPassport($passport, 'main');
    }
}
