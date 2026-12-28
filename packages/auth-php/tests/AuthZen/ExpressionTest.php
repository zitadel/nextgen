<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\AuthZen;

use PHPUnit\Framework\Attributes\DataProvider;
use PHPUnit\Framework\TestCase;
use Zitadel\Auth\AuthZen\ZitadelCelSubset;
use Zitadel\Auth\AuthZen\ZitadelEntity;
use Zitadel\Auth\AuthZen\ZitadelEvaluation;
use Zitadel\Auth\AuthZen\ZitadelIdEncoding;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Internal\Json;
use Zitadel\Auth\Tests\RecordsVectors;
use Zitadel\Auth\Tests\Vectors;

final class ExpressionTest extends TestCase
{
    use RecordsVectors;

    private const array TOKEN = ['sub' => 'ada'];

    private const array PARAMS = ['arguments' => ['id' => '7', 'n' => 2.0]];

    #[DataProvider('expressions')]
    public function testCelSubset(string $how, string $expression, mixed $want): void
    {
        if ($how === 'parts') {
            $entity = new ZitadelEntity('order', '1');
            self::assertSame($want, match ($expression) {
                'an entity' => [$entity->type, $entity->id],
                'no context' => new ZitadelEvaluation($entity, 'read', $entity)->context,
                default => array_column(ZitadelIdEncoding::cases(), 'value'),
            });

            return;
        }
        $cel = new ZitadelCelSubset();
        $file = Vectors::file('coaz');
        $token = $how === 'own' || $how === 'own refused' ? self::TOKEN : (Json::map($file['token']) ?? []);
        $params = $how === 'own' || $how === 'own refused' ? self::PARAMS : (Json::map($file['params']) ?? []);
        if ($how === 'own refused' || $how === 'refused') {
            $this->expectException(ZitadelConfigInvalidException::class);
        }

        self::assertSame($want, $cel->evaluate($expression, $token, $params));
    }

    /** @return iterable<string, array{string, string, mixed}> */
    public static function expressions(): iterable
    {
        foreach ([
            'token.sub' => 'ada', 'params.arguments.id' => '7', 'params.arguments.n' => 2.0,
            "'x'" => 'x', '"y"' => 'y', '12' => 12, '1.5' => 1.5, 'true' => true, 'false' => false,
        ] as $expression => $value) {
            yield 'reads ' . $expression => ['own', (string) $expression, ['present' => true, 'value' => $value]];
        }
        yield 'reads an exponent' => ['own', '1e3', ['present' => true, 'value' => 1000.0]];
        yield 'an absent optional claim' => ['own', 'token.?client_id', ['present' => false, 'value' => null]];
        foreach (Vectors::cases('coaz', 'expressions') as $name => [$case]) {
            $expression = Vectors::text($case['expression']);
            yield 'vector ' . $expression . ' ' . $name => ['vector', $expression, ['present' => ($case['absent'] ?? false) !== true, 'value' => $case['value'] ?? null]];
        }
        foreach ([
            'token.client_id', 'token.nope', 'params.arguments.id.more', 'size(token.sub)', 'size(token)',
            "token.sub + 'a'", 'token["sub"]', 'other.x', 'other.sub', 'token', 'NaN', '',
        ] as $expression) {
            yield "refuses '$expression'" => ['own refused', $expression, null];
        }
        foreach (Vectors::texts('coaz', 'refused') as $name => [$expression]) {
            yield "refuses the vector '$expression' $name" => ['refused', $expression, null];
        }
        // The parts of a question that an expression fills.
        yield 'an entity' => ['parts', 'an entity', ['order', '1']];
        yield 'an evaluation without context' => ['parts', 'no context', []];
        yield 'the id encodings' => ['parts', 'encodings', ['none', 'openfga']];
    }
}
