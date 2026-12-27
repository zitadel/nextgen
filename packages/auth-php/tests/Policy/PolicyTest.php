<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Policy;

use PHPUnit\Framework\Attributes\DataProvider;
use Zitadel\Auth\Dialect\ZitadelPrincipalKind;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Internal\Json;
use Zitadel\Auth\Policy\ZitadelCoazEvaluation;
use Zitadel\Auth\Policy\ZitadelCoazResource;
use Zitadel\Auth\Policy\ZitadelLoginRule;
use Zitadel\Auth\Policy\ZitadelPolicy;
use Zitadel\Auth\Policy\ZitadelProof;
use Zitadel\Auth\Policy\ZitadelTeamRule;
use Zitadel\Auth\Tests\McpTestCase;
use Zitadel\Auth\Tests\Vectors;

final class PolicyTest extends McpTestCase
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
        $rule = new ZitadelPolicy(['a'], ['admin'], new ZitadelTeamRule('teamId'), new ZitadelLoginRule(true, 300), callers: [ZitadelPrincipalKind::Service]);

        self::assertEquals($rule, ZitadelPolicy::fromMeta($rule->jsonSerialize()));
        $this->throws(ZitadelConfigInvalidException::class, fn() => ZitadelPolicy::fromMeta($rule));
    }

    private function neverReadsAMistakeAsOpen(mixed $value): void
    {
        $this->throws(ZitadelConfigInvalidException::class, fn() => ZitadelPolicy::fromMeta($value));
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
        $rule = new ZitadelPolicy(roles: ['admin'], visibleToEveryone: $everyone);

        self::assertSame(['roles' => ['admin'], 'visibleToEveryone' => $everyone], $rule->jsonSerialize());
        self::assertSame($everyone, ZitadelPolicy::fromMeta($rule->jsonSerialize())->visibleToEveryone);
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
        self::assertNull(ZitadelPolicy::fromMeta([])->visibleToEveryone);
    }

    public function testRuleWritesTheProof(): void
    {
        $rule = new ZitadelPolicy(proof: ZitadelProof::DPoP);
        self::assertSame('{"proof":"dpop"}', json_encode($rule));
        self::assertSame(ZitadelProof::DPoP, ZitadelPolicy::fromMeta(['proof' => 'dpop'])->proof);
        $bad = [['proof' => 'mtls'], ['proof' => ''], ['proof' => 'DPoP'], ['proof' => true], ['proof' => null], ['public' => true, 'proof' => 'dpop']];
        foreach ($bad as $value) {
            try {
                ZitadelPolicy::fromMeta($value);
                self::fail((string) json_encode($value));
            } catch (ZitadelConfigInvalidException) {
                $this->addToAssertionCount(1);
            }
        }
    }

    /** @return iterable<string, array{array<string, mixed>}> */
    public static function policyVectorCases(): iterable
    {
        return Vectors::cases('policy');
    }

    /** @param array<string, mixed> $case */
    #[DataProvider('policyVectorCases')]
    public function testPolicyVectors(array $case): void
    {
        $meta = Json::map($case['meta'] ?? null) ?? throw new \RuntimeException('A case has no meta.');
        if (array_key_exists('helper', $case)) {
            $helper = Json::map($case['helper']) ?? throw new \RuntimeException('A helper is not an object.');
            $value = self::helper($helper);
            // The helper and create with the same fields give the same `_meta`.
            self::assertSame($value, \Zitadel\Auth\Policy\create(self::policy(self::fieldsOfHelper($helper))));
        } else {
            $value = \Zitadel\Auth\Policy\create(self::policy(Json::map($case['create']) ?? []));
        }
        self::assertSame($meta, Json::object(Json::encode($value)) ?? []);
    }

    /**
     * @param array<string, mixed> $helper
     * @return array<string, mixed>
     */
    private static function helper(array $helper): array
    {
        if (array_key_exists('roles', $helper)) {
            return \Zitadel\Auth\Policy\roles(...Json::strings($helper['roles']));
        }
        if (array_key_exists('scopes', $helper)) {
            return \Zitadel\Auth\Policy\scopes(...Json::strings($helper['scopes']));
        }
        $list = array_values(is_array($helper['coaz'] ?? null) ? $helper['coaz'] : []);
        $id = $list[2] ?? null;

        return \Zitadel\Auth\Policy\coaz(
            Vectors::text($list[0] ?? null),
            Vectors::text($list[1] ?? null),
            is_array($id) ? \Zitadel\Auth\Policy\arg(Vectors::text(Json::map($id)['arg'] ?? null)) : Vectors::text($id),
        );
    }

    /**
     * The fields of a helper written the way `create` takes them.
     *
     * @param array<string, mixed> $helper
     * @return array<string, mixed>
     */
    private static function fieldsOfHelper(array $helper): array
    {
        if (array_key_exists('coaz', $helper)) {
            $list = is_array($helper['coaz']) ? array_values($helper['coaz']) : [];

            return ['coaz' => [['action' => $list[0] ?? '', 'resource' => ['type' => $list[1] ?? '', 'id' => $list[2] ?? '']]]];
        }

        return $helper;
    }

    /**
     * Builds a policy from the fields of a vector. An ID with `arg` is the expression of that argument.
     *
     * @param array<string, mixed> $fields
     */
    private static function policy(array $fields): ZitadelPolicy
    {
        $coaz = [];
        foreach (is_array($fields['coaz'] ?? null) ? $fields['coaz'] : [] as $item) {
            $question = Json::map($item) ?? [];
            $resource = Json::map($question['resource'] ?? null) ?? [];
            $id = $resource['id'] ?? null;
            $coaz[] = new ZitadelCoazEvaluation(
                Vectors::text($question['action'] ?? null),
                new ZitadelCoazResource(
                    Vectors::text($resource['type'] ?? null),
                    is_array($id) ? \Zitadel\Auth\Policy\arg(Vectors::text(Json::map($id)['arg'] ?? null)) : Vectors::text($id),
                ),
                Json::map($question['context'] ?? null) ?? [],
            );
        }
        $callers = [];
        foreach (Json::strings($fields['callers'] ?? []) as $name) {
            $callers[] = ZitadelPrincipalKind::from($name);
        }

        return new ZitadelPolicy(
            scopes: Json::strings($fields['scopes'] ?? []),
            roles: Json::strings($fields['roles'] ?? []),
            public: ($fields['public'] ?? false) === true,
            callers: $callers,
            visibleToEveryone: array_key_exists('visibleToEveryone', $fields) ? $fields['visibleToEveryone'] === true : null,
            coaz: $coaz,
        );
    }
}
