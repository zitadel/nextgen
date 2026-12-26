<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Mcp;

use PHPUnit\Framework\Attributes\DataProvider;
use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Dialect\ZitadelPrincipalKind;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Mcp\ZitadelAccess;
use Zitadel\Auth\Mcp\ZitadelLoginRule;
use Zitadel\Auth\Mcp\ZitadelTeamRule;

final class ZitadelAccessTest extends TestCase
{
    public function testRoundTripsTheWireForm(): void
    {
        $rule = new ZitadelAccess(['a'], ['admin'], new ZitadelTeamRule('teamId'), new ZitadelLoginRule(true, 300), callers: [ZitadelPrincipalKind::Service]);

        self::assertEquals($rule, ZitadelAccess::fromMeta($rule->jsonSerialize()));
        self::assertSame($rule, ZitadelAccess::fromMeta($rule));
    }

    #[DataProvider('malformed')]
    public function testNeverReadsAMistakeAsOpen(mixed $value): void
    {
        $this->expectException(ZitadelConfigInvalidException::class);

        ZitadelAccess::fromMeta($value);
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
    }
}
