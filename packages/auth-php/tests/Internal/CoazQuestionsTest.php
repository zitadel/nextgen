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
use Zitadel\Auth\Internal\Json;
use Zitadel\Auth\Jose\ZitadelClaims;
use Zitadel\Auth\Policy\ZitadelPolicy;
use Zitadel\Auth\Tests\Vectors;

final class CoazQuestionsTest extends TestCase
{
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
        foreach (['1' => 1.0, '1000' => 1e3, '1000000000000000' => 1e15, '0' => -0.0, '1.5' => 1.5, '1e-7' => 1e-7, '1e+21' => 1e21, '0.00001' => 1e-5] as $text => $number) {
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
        $file = Vectors::file('coaz');
        $principal = new ZitadelV4Dialect()->principal(new ZitadelClaims(Json::map($file['token']) ?? []));
        $params = Json::map($file['params']) ?? [];
        $questions = new CoazQuestions(new ZitadelCelSubset())->questions($principal, Json::map($file['mapping']) ?? [], 'tools/call', $params, 'https://mcp.test');
        self::assertNotNull($questions);
        $expected = Json::map($file['evaluation']) ?? [];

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
