<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Permission;

use PHPUnit\Framework\Attributes\DataProvider;
use Zitadel\Auth\Dialect\ZitadelPrincipal;
use Zitadel\Auth\Dialect\ZitadelPrincipalKind;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Failure\ZitadelServerRefusedException;
use Zitadel\Auth\Identifier\ZitadelRole;
use Zitadel\Auth\Identifier\ZitadelScope;
use Zitadel\Auth\Identifier\ZitadelTeamId;
use Zitadel\Auth\Identifier\ZitadelUserId;
use Zitadel\Auth\Jose\ZitadelClaims;
use Zitadel\Auth\Permission\ZitadelAction;
use Zitadel\Auth\Permission\ZitadelAnswer;
use Zitadel\Auth\Permission\ZitadelDeciderInterface;
use Zitadel\Auth\Permission\ZitadelObjectRef;
use Zitadel\Auth\Permission\ZitadelQuestion;
use Zitadel\Auth\Permission\ZitadelRoleDecider;
use Zitadel\Auth\Permission\ZitadelScopeDecider;
use Zitadel\Auth\Tests\AuthTestCase;
use Zitadel\Auth\ZitadelAuthOptions;

final class PermissionTest extends AuthTestCase
{
    /** @param \Closure(self): void $case */
    #[DataProvider('decideCases')]
    public function testDecide(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure(self): void}> */
    public static function decideCases(): iterable
    {
        yield 'a role that is held' => [static function (self $t): void {
            $ada = $t->principal(new ZitadelTeamId('acme'));
            $role = new ZitadelRole('admin');
            $auth = $t->auth(new ZitadelAuthOptions(clock: $t->clock, decider: $t->decider(1)));

            self::assertTrue($auth->can($ada, $role));
        }];
        yield 'a role of another team' => [static function (self $t): void {
            $ada = $t->principal(new ZitadelTeamId('acme'));
            $role = new ZitadelRole('admin');
            $auth = $t->auth(new ZitadelAuthOptions(clock: $t->clock, decider: $t->decider(1)));

            self::assertFalse($auth->can($ada, $role, new ZitadelTeamId('other')));
        }];
        yield 'a scope that is held' => [static function (self $t): void {
            $ada = $t->principal(new ZitadelTeamId('acme'));
            $auth = $t->auth(new ZitadelAuthOptions(clock: $t->clock, decider: $t->decider(1)));

            self::assertTrue($auth->can($ada, new ZitadelScope('orders:read')));
        }];
        yield 'an action that the decider allows' => [static function (self $t): void {
            $ada = $t->principal(new ZitadelTeamId('acme'));
            $auth = $t->auth(new ZitadelAuthOptions(clock: $t->clock, decider: $t->decider(1)));

            self::assertTrue($auth->can($ada, new ZitadelAction('edit'), object: new ZitadelObjectRef('document', '42')));
        }];
        yield 'nobody' => [static function (self $t): void {
            $nobody = new ZitadelPrincipal(ZitadelPrincipalKind::User, new ZitadelUserId('nobody'), new ZitadelClaims([]));
            $role = new ZitadelRole('admin');
            $auth = $t->auth(new ZitadelAuthOptions(clock: $t->clock, decider: $t->decider(1)));

            self::assertFalse($auth->can($nobody, $role));
        }];
        yield 'without a decider an action is an error' => [static function (self $t): void {
            $own = $t->auth();
            $t->expectException(ZitadelConfigInvalidException::class);
            $own->can($t->principal(new ZitadelTeamId('acme')), new ZitadelAction('edit'), object: new ZitadelObjectRef('document', '42'));
        }];
        yield 'without a decider a role on an object is an error' => [static function (self $t): void {
            $own = $t->auth();
            $t->expectException(ZitadelConfigInvalidException::class);
            $own->can($t->principal(new ZitadelTeamId('acme')), new ZitadelRole('admin'), object: new ZitadelObjectRef('document', '42'));
        }];
        yield 'without a decider the token still decides a role' => [static function (self $t): void {
            $own = $t->auth();

            self::assertTrue($own->can($t->principal(new ZitadelTeamId('acme')), new ZitadelRole('admin')));
        }];
        yield 'with an answer that is missing an action is an error' => [static function (self $t): void {
            $own = $t->auth(new ZitadelAuthOptions(clock: $t->clock, decider: $t->decider(0)));
            $t->expectException(ZitadelServerRefusedException::class);
            $own->can($t->principal(new ZitadelTeamId('acme')), new ZitadelAction('edit'), object: new ZitadelObjectRef('document', '42'));
        }];
        yield 'with an answer that is missing a role on an object is an error' => [static function (self $t): void {
            $own = $t->auth(new ZitadelAuthOptions(clock: $t->clock, decider: $t->decider(0)));
            $t->expectException(ZitadelServerRefusedException::class);
            $own->can($t->principal(new ZitadelTeamId('acme')), new ZitadelRole('admin'), object: new ZitadelObjectRef('document', '42'));
        }];
        yield 'with an answer that is missing the token still decides a role' => [static function (self $t): void {
            $own = $t->auth(new ZitadelAuthOptions(clock: $t->clock, decider: $t->decider(0)));

            self::assertTrue($own->can($t->principal(new ZitadelTeamId('acme')), new ZitadelRole('admin')));
        }];
        yield 'no objects need no decider' => [static function (self $t): void {
            self::assertSame([], $t->auth()->decideAll($t->principal(new ZitadelTeamId('acme')), new ZitadelAction('edit'), []));
        }];
        yield 'the role decider answers roles only' => [static function (self $t): void {
            $ada = $t->principal(new ZitadelTeamId('acme'));
            $role = new ZitadelRole('admin');
            $questions = [
                new ZitadelQuestion($ada, $role),
                new ZitadelQuestion($ada, new ZitadelRole('other')),
                new ZitadelQuestion($ada, new ZitadelScope('orders:read')),
                new ZitadelQuestion($ada, $role, new ZitadelObjectRef('document', '42')),
            ];

            self::assertSame([true, false, false, false], array_column(new ZitadelRoleDecider()->decide($questions), 'allowed'));
        }];
        yield 'the scope decider answers scopes only' => [static function (self $t): void {
            $ada = $t->principal(new ZitadelTeamId('acme'));
            $role = new ZitadelRole('admin');
            $questions = [
                new ZitadelQuestion($ada, $role),
                new ZitadelQuestion($ada, new ZitadelRole('other')),
                new ZitadelQuestion($ada, new ZitadelScope('orders:read')),
                new ZitadelQuestion($ada, $role, new ZitadelObjectRef('document', '42')),
            ];

            self::assertSame([false, false, true, false], array_column(new ZitadelScopeDecider()->decide($questions), 'allowed'));
        }];
        yield 'the role decider gives a reason' => [static function (self $t): void {
            $ada = $t->principal(new ZitadelTeamId('acme'));
            $role = new ZitadelRole('admin');

            self::assertSame('role held', new ZitadelRoleDecider()->decide([new ZitadelQuestion($ada, $role)])[0]->reason);
        }];
        yield 'a question keeps its context' => [static function (self $t): void {
            $ada = $t->principal(new ZitadelTeamId('acme'));
            $role = new ZitadelRole('admin');

            self::assertSame(['a' => 1], new ZitadelQuestion($ada, $role, context: ['a' => 1])->context);
        }];
        yield 'an answer keeps its reason' => [static function (self $t): void {
            self::assertSame('why', new ZitadelAnswer(false, 'why')->reason);
        }];
        yield 'an action is its name' => [static function (self $t): void {
            self::assertSame('orders.refund', (string) new ZitadelAction('orders.refund'));
        }];
        yield 'an action needs a name' => [static function (self $t): void {
            $t->expectException(ZitadelConfigInvalidException::class);
            new ZitadelAction('');
        }];
        yield 'an object needs a type' => [static function (self $t): void {
            $t->expectException(ZitadelConfigInvalidException::class);
            new ZitadelObjectRef('', '1');
        }];
        yield 'an object needs an id' => [static function (self $t): void {
            $t->expectException(ZitadelConfigInvalidException::class);
            new ZitadelObjectRef('order', '');
        }];
    }

    /** A role belongs to a team. Without an active team, no role counts. */
    public function testARoleNeedsATeam(): void
    {
        $answers = new ZitadelRoleDecider()->decide([new ZitadelQuestion($this->principal(null), new ZitadelRole('admin'))]);

        self::assertFalse($answers[0]->allowed);
    }

    public function testARoleOfNoTeamIsNotHeld(): void
    {
        $principal = new ZitadelPrincipal(ZitadelPrincipalKind::User, new ZitadelUserId('ada'), new ZitadelClaims([]), roles: ['admin' => []]);
        $answers = new ZitadelRoleDecider()->decide([new ZitadelQuestion($principal, new ZitadelRole('admin'))]);

        self::assertFalse($answers[0]->allowed);
    }

    private function principal(?ZitadelTeamId $team): ZitadelPrincipal
    {
        return new ZitadelPrincipal(
            ZitadelPrincipalKind::User,
            new ZitadelUserId('ada'),
            new ZitadelClaims([]),
            team: $team,
            roles: ['admin' => ['acme']],
            scopes: [new ZitadelScope('orders:read')],
        );
    }

    private function decider(int $answers): ZitadelDeciderInterface
    {
        return new readonly class ($answers) implements ZitadelDeciderInterface {
            public function __construct(private int $answers) {}

            #[\Override]
            public function decide(array $questions): array
            {
                return array_fill(0, $this->answers, new ZitadelAnswer(true));
            }
        };
    }
}
