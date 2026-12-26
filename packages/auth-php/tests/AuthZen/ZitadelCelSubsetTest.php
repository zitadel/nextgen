<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\AuthZen;

use PHPUnit\Framework\Attributes\DataProvider;
use PHPUnit\Framework\TestCase;
use Zitadel\Auth\AuthZen\ZitadelCelSubset;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Internal\Json;
use Zitadel\Auth\Tests\Vectors;

final class ZitadelCelSubsetTest extends TestCase
{
    #[DataProvider('expressions')]
    public function testSelectsAndReadsLiterals(string $expression, bool $present, mixed $value): void
    {
        $result = new ZitadelCelSubset()->evaluate($expression, ['sub' => 'u'], ['arguments' => ['n' => 5]]);

        self::assertSame(['present' => $present, 'value' => $value], $result);
    }

    /** @return iterable<array{string, bool, mixed}> */
    public static function expressions(): iterable
    {
        yield ['token.sub', true, 'u'];
        yield ['params.arguments.n', true, 5];
        yield ['token.?nope', false, null];
        yield ["'x'", true, 'x'];
        yield ['"y"', true, 'y'];
        yield ['1.5', true, 1.5];
        yield ['false', true, false];
    }

    #[DataProvider('refused')]
    public function testRefusesEverythingElse(string $expression): void
    {
        $this->expectException(ZitadelConfigInvalidException::class);

        new ZitadelCelSubset()->evaluate($expression, [], []);
    }

    /** @return iterable<array{string}> */
    public static function refused(): iterable
    {
        yield ['token.nope'];
        yield ['size(token)'];
        yield ['token["sub"]'];
        yield ['other.sub'];
    }

    public function testMatchesTheSharedVectors(): void
    {
        $file = Vectors::file('coaz');
        $token = Json::map($file['token']) ?? [];
        $params = Json::map($file['params']) ?? [];
        $cel = new ZitadelCelSubset();
        foreach (Vectors::cases('coaz', 'expressions') as [$case]) {
            $result = $cel->evaluate(Vectors::text($case['expression']), $token, $params);

            self::assertSame(($case['absent'] ?? false) !== true, $result['present'], Vectors::text($case['expression']));
            self::assertSame($case['value'] ?? null, $result['value']);
        }
        foreach (Json::strings($file['refused']) as $expression) {
            try {
                $cel->evaluate($expression, $token, $params);
                self::fail('The expression was accepted: ' . $expression);
            } catch (ZitadelConfigInvalidException) {
            }
        }
    }
}
