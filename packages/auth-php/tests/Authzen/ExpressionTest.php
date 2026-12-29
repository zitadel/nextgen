<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Authzen;

use PHPUnit\Framework\Attributes\DataProvider;
use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Authzen\ZitadelCelSubset;
use Zitadel\Auth\Authzen\ZitadelEntity;
use Zitadel\Auth\Authzen\ZitadelEvaluation;
use Zitadel\Auth\Authzen\ZitadelIdEncoding;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;

final class ExpressionTest extends TestCase
{
    private const array COAZ = [
        'token' => [
            'sub' => 'ada',
            'aud' => [
                'x',
            ],
        ],
        'params' => [
            'name' => 'refund',
            'arguments' => [
                'invoiceId' => '7',
                'amount' => 2,
            ],
        ],
        'expressions' => [
            [
                'expression' => 'token.sub',
                'value' => 'ada',
            ],
            [
                'expression' => 'params.arguments.invoiceId',
                'value' => '7',
            ],
            [
                'expression' => 'params.arguments.amount',
                'value' => 2,
            ],
            [
                'expression' => 'params.name',
                'value' => 'refund',
            ],
            [
                'expression' => '\'text\'',
                'value' => 'text',
            ],
            [
                'expression' => '12',
                'value' => 12,
            ],
            [
                'expression' => 'true',
                'value' => true,
            ],
            [
                'expression' => 'token.?client_id',
                'absent' => true,
            ],
        ],
        'refused' => [
            'token.client_id',
            'size(token.sub)',
            'token.sub + \'a\'',
            'other.x',
            'token',
            'params.arguments.invoiceId.more',
        ],
        'mapping' => [
            'net.openid.authzen/coaz-mcp' => [
                'evaluation' => [
                    'subject' => [
                        'type' => 'identity',
                        'id' => '$token.sub',
                    ],
                    'action' => [
                        'name' => 'can_refund',
                    ],
                    'resource' => [
                        'type' => 'invoice',
                        'id' => '$params.arguments.invoiceId',
                    ],
                    'context' => [
                        'agent' => '$token.?nothing',
                        'amount' => '$params.arguments.amount',
                        'literal' => '$$5',
                    ],
                ],
            ],
        ],
        'evaluation' => [
            'subject' => [
                'type' => 'identity',
                'id' => 'ada',
            ],
            'action' => [
                'name' => 'can_refund',
            ],
            'resource' => [
                'type' => 'invoice',
                'id' => '7',
            ],
            'context' => [
                'amount' => 2,
                'literal' => '$5',
            ],
        ],
    ];

    private const array TOKEN = ['sub' => 'ada'];

    private const array PARAMS = ['arguments' => ['id' => '7', 'n' => 2.0]];

    #[DataProvider('expressionsProvider')]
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
        $token = $how === 'own' || $how === 'own refused' ? self::TOKEN : self::COAZ['token'];
        $params = $how === 'own' || $how === 'own refused' ? self::PARAMS : self::COAZ['params'];
        if ($how === 'own refused' || $how === 'refused') {
            $this->expectException(ZitadelConfigInvalidException::class);
        }

        self::assertSame($want, $cel->evaluate($expression, $token, $params));
    }

    /** @return iterable<string, array{string, string, mixed}> */
    public static function expressionsProvider(): iterable
    {
        yield 'fills token.sub' => ['own', 'token.sub', ['present' => true, 'value' => 'ada']];
        yield 'fills params.arguments.id' => ['own', 'params.arguments.id', ['present' => true, 'value' => '7']];
        yield 'fills params.arguments.n' => ['own', 'params.arguments.n', ['present' => true, 'value' => 2.0]];
        yield 'fills a single-quoted string' => ['own', "'x'", ['present' => true, 'value' => 'x']];
        yield 'fills a double-quoted string' => ['own', '"y"', ['present' => true, 'value' => 'y']];
        yield 'fills 12' => ['own', '12', ['present' => true, 'value' => 12]];
        yield 'fills 1.5' => ['own', '1.5', ['present' => true, 'value' => 1.5]];
        yield 'fills true' => ['own', 'true', ['present' => true, 'value' => true]];
        yield 'fills false' => ['own', 'false', ['present' => true, 'value' => false]];
        yield 'reads an exponent' => ['own', '1e3', ['present' => true, 'value' => 1000.0]];
        yield 'leaves a missing optional key out' => ['own', 'token.?client_id', ['present' => false, 'value' => null]];
        foreach (self::COAZ['expressions'] as $index => $case) {
            $expression = $case['expression'];
            yield 'vector ' . $expression . ' ' . $index => ['vector', $expression, ['present' => ($case['absent'] ?? false) !== true, 'value' => $case['value'] ?? null]];
        }
        yield 'refuses token.client_id' => ['own refused', 'token.client_id', null];
        yield 'refuses token.nope' => ['own refused', 'token.nope', null];
        yield 'refuses params.arguments.id.more' => ['own refused', 'params.arguments.id.more', null];
        yield 'refuses size(token.sub)' => ['own refused', 'size(token.sub)', null];
        yield 'refuses size(token)' => ['own refused', 'size(token)', null];
        yield 'refuses token.sub + a string' => ['own refused', "token.sub + 'a'", null];
        yield 'refuses token["sub"]' => ['own refused', 'token["sub"]', null];
        yield 'refuses other.x' => ['own refused', 'other.x', null];
        yield 'refuses other.sub' => ['own refused', 'other.sub', null];
        yield 'refuses token' => ['own refused', 'token', null];
        yield 'refuses NaN' => ['own refused', 'NaN', null];
        yield 'refuses an empty expression' => ['own refused', '', null];
        foreach (self::COAZ['refused'] as $index => $expression) {
            yield "refuses the vector '$expression' $index" => ['refused', $expression, null];
        }
        // The parts of a question that an expression fills.
        yield 'an entity' => ['parts', 'an entity', ['order', '1']];
        yield 'an evaluation without context' => ['parts', 'no context', []];
        yield 'the id encodings' => ['parts', 'encodings', ['none', 'openfga']];
    }
}
