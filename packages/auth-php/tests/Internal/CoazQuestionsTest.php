<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Internal;

use PHPUnit\Framework\TestCase;
use Zitadel\Auth\AuthZen\ZitadelCelSubset;
use Zitadel\Auth\Dialect\ZitadelPrincipal;
use Zitadel\Auth\Dialect\ZitadelPrincipalKind;
use Zitadel\Auth\Dialect\ZitadelV4Dialect;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Identifier\ZitadelUserId;
use Zitadel\Auth\Internal\CoazQuestions;
use Zitadel\Auth\Jose\ZitadelClaims;
use Zitadel\Auth\Policy\ZitadelPolicy;

final class CoazQuestionsTest extends TestCase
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

    public function testUsesTheDefaultMappingAndKeepsRequestValuesAsData(): void
    {
        $questions = $this->build([], 'tools/call', ['name' => '$token.sub']);

        self::assertSame('$token.sub', $questions[0]->resource->id ?? null);
        self::assertNull($this->build([], 'unknown/method', []));
    }

    public function testFillsADeclaredMappingAndRefusesAnotherSubject(): void
    {
        $meta = static fn(string $subject): array => ['net.openid.authzen/coaz-mcp' => ['evaluation' => [
            'subject' => ['type' => 'identity', 'id' => $subject],
            'action' => ['name' => 'refund'],
            'resource' => ['type' => 'invoice', 'id' => '$params.arguments.id'],
        ]]];
        $questions = $this->build($meta('$token.sub'), 'tools/call', ['arguments' => ['id' => '7']]);
        self::assertSame('7', $questions[0]->resource->id ?? null);
        // A number is written as JavaScript writes it.
        foreach (['1' => 1.0, '1000' => 1e3, '1000000000000000' => 1e15, '0' => -0.0, '-7' => -7, '9007199254740991' => 9007199254740991] as $text => $number) {
            self::assertSame((string) $text, $this->build($meta('$token.sub'), 'tools/call', ['arguments' => ['id' => $number]])[0]->resource->id ?? null);
        }
        foreach (["$'x'", '$true', '$1e3'] as $literal) {
            try {
                $this->build(['net.openid.authzen/coaz-mcp' => ['evaluation' => ['action' => ['name' => $literal], 'resource' => ['type' => 't', 'id' => 'x']]]], 'tools/call', []);
                self::fail($literal . ' was accepted.');
            } catch (ZitadelConfigInvalidException) {
            }
        }
        $listen = $this->build([], 'subscriptions/listen', ['notifications' => ['resourceSubscriptions' => ['$token.sub']]]);
        self::assertSame(['notifications' => ['resourceSubscriptions' => ['$token.sub']]], $listen[0]->context ?? null);

        $this->expectException(ZitadelConfigInvalidException::class);
        $this->build($meta('admin'), 'tools/call', ['arguments' => ['id' => '7']]);
    }

    #[\PHPUnit\Framework\Attributes\TestWith([1.5])]
    #[\PHPUnit\Framework\Attributes\TestWith([1e-7])]
    #[\PHPUnit\Framework\Attributes\TestWith([9007199254740992])]
    #[\PHPUnit\Framework\Attributes\TestWith([1e21])]
    #[\PHPUnit\Framework\Attributes\TestWith([1e30])]
    public function testRefusesTheNumber(int|float $number): void
    {
        $meta = ['net.openid.authzen/coaz-mcp' => ['evaluation' => [
            'action' => ['name' => 'read'],
            'resource' => ['type' => 'doc', 'id' => '$params.arguments.id'],
        ]]];
        $this->expectException(ZitadelConfigInvalidException::class);

        $this->build($meta, 'tools/call', ['arguments' => ['id' => $number]]);
    }

    /**
     * @param array<array-key, mixed> $meta
     * @param array<array-key, mixed> $params
     * @return list<\Zitadel\Auth\AuthZen\ZitadelEvaluation>|null
     */
    private function build(array $meta, string $method, array $params): ?array
    {
        $principal = new ZitadelPrincipal(ZitadelPrincipalKind::User, new ZitadelUserId('u'), new ZitadelClaims(['sub' => 'u']));

        return new CoazQuestions(new ZitadelCelSubset())->questions($principal, $meta, $method, $params, 'server');
    }

    public function testBuildsTheSharedEvaluation(): void
    {
        $principal = new ZitadelV4Dialect()->principal(new ZitadelClaims(self::COAZ['token']));
        $questions = new CoazQuestions(new ZitadelCelSubset())->questions($principal, self::COAZ['mapping'], 'tools/call', self::COAZ['params'], 'https://mcp.test');
        self::assertNotNull($questions);
        $expected = self::COAZ['evaluation'];

        $question = $questions[0] ?? null;
        self::assertNotNull($question);

        self::assertEquals(
            $expected,
            [
                'subject' => ['type' => $question->subject->type, 'id' => $question->subject->id],
                'action' => ['name' => $question->action],
                'resource' => ['type' => $question->resource->type, 'id' => $question->resource->id],
                'context' => $question->context,
            ],
        );
    }

    public function testRefusesASubjectInsideAnEvaluationsEntry(): void
    {
        $subject = ['type' => 'identity', 'id' => '$token.sub'];
        $entry = ['subject' => $subject, 'action' => ['name' => 'a'], 'resource' => ['type' => 'd', 'id' => 'x']];
        $principal = new ZitadelPrincipal(ZitadelPrincipalKind::User, new ZitadelUserId('u'), new ZitadelClaims(['sub' => 'u']));
        $this->expectException(ZitadelConfigInvalidException::class);

        new CoazQuestions(new ZitadelCelSubset())->questions(
            $principal,
            [ZitadelPolicy::COAZ_KEY => ['evaluations' => [$entry]]],
            'tools/call',
            [],
            'server',
        );
    }
}
