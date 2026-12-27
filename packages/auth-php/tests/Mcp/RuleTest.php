<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Mcp;

use PHPUnit\Framework\Attributes\DataProvider;
use Zitadel\Auth\Dialect\ZitadelPrincipalKind;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Mcp\ZitadelAccess;
use Zitadel\Auth\Mcp\ZitadelLoginRule;
use Zitadel\Auth\Mcp\ZitadelProof;
use Zitadel\Auth\Mcp\ZitadelTeamRule;

final class RuleTest extends McpTestCase
{
    #[DataProvider('parseRuleCases')]
    public function testParseRule(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure(self): void}> */
    public static function parseRuleCases(): iterable
    {
        yield 'the wire form' => [static fn(self $t) => $t->roundTripsTheWireForm()];
        foreach (self::malformed() as $name => $row) {
            yield 'malformed: ' . self::named($name, $row) => [static fn(self $t) => $t->neverReadsAMistakeAsOpen(...$row)];
        }
        yield 'a login rule' => [static fn(self $t) => $t->writesOnlyWhatIsSetOfALogin()];
        yield 'a team rule' => [static fn(self $t) => $t->writesOnlyWhatIsSetOfATeam()];
    }

    #[DataProvider('ruleWritesTheVisibilityCases')]
    public function testRuleWritesTheVisibility(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure(self): void}> */
    public static function ruleWritesTheVisibilityCases(): iterable
    {
        yield 'to everyone' => [static fn(self $t) => $t->keepsWhoSeesTheEntryAsWritten(true)];
        yield 'to nobody else' => [static fn(self $t) => $t->keepsWhoSeesTheEntryAsWritten(false)];
        yield 'not said' => [static fn(self $t) => $t->leavesTheVisibilityOpen()];
    }

    private function roundTripsTheWireForm(): void
    {
        $rule = new ZitadelAccess(['a'], ['admin'], new ZitadelTeamRule('teamId'), new ZitadelLoginRule(true, 300), callers: [ZitadelPrincipalKind::Service]);

        self::assertEquals($rule, ZitadelAccess::fromMeta($rule->jsonSerialize()));
        self::assertSame($rule, ZitadelAccess::fromMeta($rule));
    }

    private function neverReadsAMistakeAsOpen(mixed $value): void
    {
        $this->throws(ZitadelConfigInvalidException::class, fn() => ZitadelAccess::fromMeta($value));
    }

    /** @return iterable<array{mixed}> */
    public static function malformed(): iterable
    {
        yield ['public'];
        yield [['publik' => true]];
        yield [['public' => 'true']];
        yield [['public' => true, 'scopes' => ['a']]];
        yield [['scopes' => 'a']];
        yield [['roles' => [1]]];
        yield [['roles' => ['']]];
        yield [['login' => ['maxAgeSeconds' => 0]]];
        yield [['login' => ['maxAge' => 1]]];
        yield [['team' => ['argument' => '']]];
        yield [['callers' => []]];
        yield [['callers' => ['robot']]];
        yield [['visibleToEveryone' => 'true']];
        yield [['visibleToEveryone' => null]];
        yield [['public' => true, 'visibleToEveryone' => true]];
    }

    private function keepsWhoSeesTheEntryAsWritten(bool $everyone): void
    {
        $rule = new ZitadelAccess(roles: ['admin'], visibleToEveryone: $everyone);

        self::assertSame(['roles' => ['admin'], 'visibleToEveryone' => $everyone], $rule->jsonSerialize());
        self::assertSame($everyone, ZitadelAccess::fromMeta($rule->jsonSerialize())->visibleToEveryone);
    }

    private function writesOnlyWhatIsSetOfALogin(): void
    {
        self::assertSame([], new ZitadelLoginRule()->jsonSerialize());
        self::assertSame(['mfa' => true, 'maxAgeSeconds' => 5], new ZitadelLoginRule(true, 5)->jsonSerialize());
    }

    private function writesOnlyWhatIsSetOfATeam(): void
    {
        self::assertSame(['required' => true], new ZitadelTeamRule()->jsonSerialize());
        self::assertSame(['argument' => 't'], new ZitadelTeamRule('t', false)->jsonSerialize());
    }

    private function leavesTheVisibilityOpen(): void
    {
        self::assertNull(ZitadelAccess::fromMeta([])->visibleToEveryone);
    }

    public function testRuleWritesTheProof(): void
    {
        $rule = new ZitadelAccess(proof: ZitadelProof::DPoP);
        self::assertSame('{"proof":"dpop"}', json_encode($rule));
        self::assertSame(ZitadelProof::DPoP, ZitadelAccess::fromMeta(['proof' => 'dpop'])->proof);
        $bad = [['proof' => 'mtls'], ['proof' => ''], ['proof' => 'DPoP'], ['proof' => true], ['proof' => null], ['public' => true, 'proof' => 'dpop']];
        foreach ($bad as $value) {
            try {
                ZitadelAccess::fromMeta($value);
                self::fail((string) json_encode($value));
            } catch (ZitadelConfigInvalidException) {
                $this->addToAssertionCount(1);
            }
        }
    }
}
