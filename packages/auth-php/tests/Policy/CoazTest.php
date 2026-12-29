<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Policy;

use Mcp\Schema\Tool;
use Mcp\Server\Capability\Registry;
use OpenTelemetry\API\Instrumentation\Configurator;
use OpenTelemetry\SDK\Trace\SpanDataInterface;
use OpenTelemetry\SDK\Trace\SpanExporter\InMemoryExporter;
use OpenTelemetry\SDK\Trace\SpanProcessor\SimpleSpanProcessor;
use OpenTelemetry\SDK\Trace\TracerProvider;
use PHPUnit\Framework\Attributes\DataProvider;
use Psr\Http\Message\ResponseInterface;
use Zitadel\Auth\Authzen\ZitadelCelSubset;
use Zitadel\Auth\Authzen\ZitadelCoazEvaluatorInterface;
use Zitadel\Auth\Authzen\ZitadelEvaluation;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Failure\ZitadelErrorCode;
use Zitadel\Auth\Failure\ZitadelServerUnavailableException;
use Zitadel\Auth\Identifier\ZitadelResourceUrl;
use Zitadel\Auth\Internal\Json;
use Zitadel\Auth\Permission\ZitadelAnswer;
use Zitadel\Auth\Authzen\ZitadelCoazEvaluation;
use Zitadel\Auth\Authzen\ZitadelCoazResource;
use Zitadel\Auth\Policy\ZitadelMcpEndpoint;
use Zitadel\Auth\Policy\ZitadelPolicy;
use Zitadel\Auth\Telemetry\ZitadelAttributes;
use Zitadel\Auth\Tests\McpTestCase;

final class CoazTest extends McpTestCase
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

    #[DataProvider('coazCases')]
    public function testCoaz(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure(self): void}> */
    public static function coazCases(): iterable
    {
        yield 'the request is data' => [static fn(self $t) => $t->asksWithTheValuesOfTheRequestAsData()];
        yield 'the default question' => [static fn(self $t) => $t->asksTheDefaultQuestion()];
        yield 'the question of a list' => [static fn(self $t) => $t->asksAboutTheServerForAList()];
        foreach ([
            'no' => ['tools/call', ['name' => 'plain'], false, '-32001'],
            'unknown method' => ['things/do', [], false, '-32001'],
            'unfilled' => ['tools/call', ['name' => 'refund'], false, '-32602'],
            'pdp down' => ['tools/call', ['name' => 'plain'], true, '-32603'],
        ] as $name => $row) {
            yield 'refused: ' . self::named($name, $row) => [static fn(self $t) => $t->refusesWithoutRunningTheTool(...$row)];
        }
        yield 'the span of a refusal' => [static fn(self $t) => $t->saysInTheSpanWhyItRefused()];
        yield 'an expression outside the subset' => [static fn(self $t) => $t->refusesAnExpressionOutsideTheSubset()];
        yield 'ping is not asked' => [static fn(self $t) => $t->doesNotAskAboutPing()];
        yield 'asks and fails closed' => [static fn(self $t) => $t->asksThePolicyDecisionPointAndFailsClosed()];
        yield 'more answers than questions' => [static fn(self $t) => $t->refusesMoreAnswersThanQuestions()];
        yield 'keeps the context' => [static fn(self $t) => $t->keepsTheContext()];
        yield 'writes type and id' => [static fn(self $t) => $t->writesTypeAndId()];
        yield 'the caller is the subject' => [static fn(self $t) => $t->namesTheCallerAsSubject()];
    }

    #[DataProvider('coazVectorsCases')]
    public function testCoazVectors(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure(self): void}> */
    public static function coazVectorsCases(): iterable
    {
        foreach (self::COAZ['expressions'] as $name => $case) {
            $expression = $case['expression'];
            yield 'evaluates ' . $expression . ' ' . $name => [static fn(self $t) => $t->evaluatesAsTheVector($expression, $case)];
        }
        foreach (self::COAZ['refused'] as $name => $expression) {
            yield 'refuses ' . $expression . ' ' . $name => [static fn(self $t) => $t->refusesTheExpression($expression)];
        }
    }

    public function testCoazMappingVectors(): void
    {
        $file = self::COAZ;
        $engine = new class implements ZitadelCoazEvaluatorInterface {
            /** @var list<ZitadelEvaluation> */
            public array $asked = [];

            public function evaluate(array $questions): array
            {
                array_push($this->asked, ...$questions);

                return array_map(static fn(): ZitadelAnswer => new ZitadelAnswer(true), $questions);
            }
        };
        $registry = new Registry();
        $registry->registerTool(new Tool('refund', null, ['type' => 'object', 'properties' => [], 'required' => []], null, null, meta: Json::object((string) json_encode($file['mapping']))), static fn(): string => '');
        $endpoint = new ZitadelMcpEndpoint($this->auth(), $registry, new ZitadelResourceUrl(self::URL), decider: $engine);
        $response = $this->send($endpoint, $this->bearer(['sub' => 'ada']), 'tools/call', ['name' => 'refund', 'arguments' => ['invoiceId' => '7', 'amount' => 2]]);

        self::assertSame(200, $response->getStatusCode());
        self::assertCount(1, $engine->asked);
        $want = self::map($file['evaluation']);
        $got = $engine->asked[0];
        self::assertSame(self::map($want['subject'] ?? null), ['type' => $got->subject->type, 'id' => $got->subject->id]);
        self::assertSame(self::map($want['resource'] ?? null), ['type' => $got->resource->type, 'id' => $got->resource->id]);
        self::assertSame(self::map($want['action'] ?? null)['name'] ?? null, $got->action);
        self::assertSame(json_encode($want['context'] ?? null), json_encode($got->context));
    }

    #[DataProvider('anonymousCallersDoNotSkipThePolicyCases')]
    public function testAnonymousCallersDoNotSkipThePolicy(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure(self): void}> */
    public static function anonymousCallersDoNotSkipThePolicyCases(): iterable
    {
        yield 'a public entry with a mapping' => [static fn(self $t) => $t->asksAnAnonymousCallerToLogInForAPublicEntryWithAMapping()];
        yield 'tools' => [static fn(self $t) => $t->listsNoMappedEntryWithoutAToken('tools/list', 'tools', 'name')];
        yield 'resources' => [static fn(self $t) => $t->listsNoMappedEntryWithoutAToken('resources/list', 'resources', 'uri')];
    }

    #[DataProvider('subscriptionsFollowTheMappingsCases')]
    public function testSubscriptionsFollowTheMappings(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure(self): void}> */
    public static function subscriptionsFollowTheMappingsCases(): iterable
    {
        yield 'asks the mapping of each resource' => [static fn(self $t) => $t->asksTheDeclaredMappingOfEverySubscribedResource()];
        yield 'too many subscriptions' => [static fn(self $t) => $t->limitsTheSubscriptionsOfOneMessage()];
    }

    private function asksThePolicyDecisionPointAndFailsClosed(): void
    {
        $seen = null;
        $deny = new class implements ZitadelCoazEvaluatorInterface {
            public function evaluate(array $questions): array
            {
                return [new ZitadelAnswer(false)];
            }
        };
        $response = $this->endpoint(decider: $deny)->process($this->call('open', []), $this->handler($seen));

        self::assertStringContainsString('"code":-32001', (string) $response->getBody());
        self::assertNull($seen);
    }

    private function refusesMoreAnswersThanQuestions(): void
    {
        $coaz = new class implements ZitadelCoazEvaluatorInterface {
            #[\Override]
            public function evaluate(array $evaluations): array
            {
                return [new ZitadelAnswer(true), new ZitadelAnswer(true)];
            }
        };
        $response = $this->send($this->guard($coaz), $this->bearer(), 'tools/call', ['name' => 'plain']);

        self::assertStringContainsString('permission_missing', (string) $response->getBody());
    }

    private function keepsTheContext(): void
    {
        $evaluation = new ZitadelCoazEvaluation('a', new ZitadelCoazResource('t', '1'), ['k' => 'v']);

        self::assertSame(['k' => 'v'], $evaluation->jsonSerialize()['context'] ?? null);
    }

    private function writesTypeAndId(): void
    {
        self::assertSame(['type' => 't', 'id' => '$params.id'], new ZitadelCoazResource('t', '$params.id')->jsonSerialize());
    }

    private function namesTheCallerAsSubject(): void
    {
        $mapping = (new ZitadelPolicy(coaz: [new ZitadelCoazEvaluation('can', new ZitadelCoazResource('t', '1'))]))->meta()[ZitadelPolicy::COAZ_KEY];

        self::assertSame(
            ['evaluation' => [
                'subject' => ['type' => 'identity', 'id' => '$token.sub'],
                'action' => ['name' => 'can'],
                'resource' => ['type' => 't', 'id' => '1'],
            ]],
            $mapping,
        );
    }

    private function asksAnAnonymousCallerToLogInForAPublicEntryWithAMapping(): void
    {
        $response = $this->send($this->guard($this->decider()), null, 'tools/call', ['name' => 'open']);

        self::assertSame(401, $response->getStatusCode());
    }

    private function asksTheDeclaredMappingOfEverySubscribedResource(): void
    {
        $response = $this->send($this->guard($this->decider()), $this->bearer(), 'subscriptions/listen', [
            'notifications' => ['resourceSubscriptions' => ['doc://mapped']],
        ]);

        self::assertContains('secret x', $this->asked);
        self::assertStringContainsString('permission_missing', (string) $response->getBody());
    }

    private function limitsTheSubscriptionsOfOneMessage(): void
    {
        $response = $this->send($this->guard($this->decider()), $this->bearer(), 'subscriptions/listen', [
            'notifications' => ['resourceSubscriptions' => array_fill(0, 20, 'doc://plain')],
        ]);

        self::assertSame(400, $response->getStatusCode());
        self::assertSame([], $this->asked);
    }

    /**
     * A endpoint with a mapped, a plain and a wrong tool, and what its decision point got.
     *
     * @param \ArrayObject<int, ZitadelEvaluation> $asked
     * @param array<array-key, mixed> $params
     */
    private function asked(\ArrayObject $asked, string $method, array $params, bool $allow = true, bool $down = false): ResponseInterface
    {
        $engine = new readonly class ($asked, $allow, $down) implements ZitadelCoazEvaluatorInterface {
            /** @param \ArrayObject<int, ZitadelEvaluation> $asked */
            public function __construct(private \ArrayObject $asked, private bool $allow, private bool $down) {}

            public function evaluate(array $questions): array
            {
                if (count($this->asked) === 0) {
                    foreach ($questions as $question) {
                        $this->asked->append($question);
                    }
                }
                if ($this->down) {
                    throw new ZitadelServerUnavailableException('down');
                }

                return array_map(fn(): ZitadelAnswer => new ZitadelAnswer($this->allow), $questions);
            }
        };
        $registry = new Registry();
        $mapping = (new ZitadelPolicy(coaz: [new ZitadelCoazEvaluation('can_refund', new ZitadelCoazResource('invoice', '$params.arguments.invoice'), ['note' => '$$5', 'agent' => '$token.?nothing'])]))->meta()[ZitadelPolicy::COAZ_KEY];
        $registry->registerTool($this->tool('refund', mapping: $mapping), static fn(): string => '');
        $registry->registerTool($this->tool('plain'), static fn(): string => '');
        $registry->registerTool($this->tool('bad', mapping: (new ZitadelPolicy(coaz: [new ZitadelCoazEvaluation('x', new ZitadelCoazResource('t', '$size(params)'))]))->meta()[ZitadelPolicy::COAZ_KEY]), static fn(): string => '');
        $endpoint = new ZitadelMcpEndpoint($this->auth(), $registry, new ZitadelResourceUrl(self::URL), decider: $engine);

        return $this->send($endpoint, $this->bearer(), $method, $params);
    }

    private function asksWithTheValuesOfTheRequestAsData(): void
    {
        /** @var \ArrayObject<int, ZitadelEvaluation> $asked */
        $asked = new \ArrayObject();

        self::assertSame('passed', (string) $this->asked($asked, 'tools/call', ['name' => 'refund', 'arguments' => ['invoice' => '$token.sub']])->getBody());
        $question = $asked[0];
        self::assertInstanceOf(ZitadelEvaluation::class, $question);
        self::assertSame(['can_refund', '$token.sub', 'u', ['note' => '$5']], [$question->action, $question->resource->id, $question->subject->id, $question->context]);
    }

    private function asksTheDefaultQuestion(): void
    {
        /** @var \ArrayObject<int, ZitadelEvaluation> $asked */
        $asked = new \ArrayObject();
        $this->asked($asked, 'tools/call', ['name' => 'plain']);

        self::assertSame(['tools/call', 'plain'], [$asked[0]?->action, $asked[0]?->resource->id]);
    }

    private function asksAboutTheServerForAList(): void
    {
        /** @var \ArrayObject<int, ZitadelEvaluation> $asked */
        $asked = new \ArrayObject();
        $this->asked($asked, 'tools/list', []);

        self::assertSame(['mcp_server', self::URL], [$asked[0]?->resource->type, $asked[0]?->resource->id]);
    }

    /** @param array<array-key, mixed> $params */
    private function refusesWithoutRunningTheTool(string $method, array $params, bool $down, string $code): void
    {
        $response = $this->asked(new \ArrayObject(), $method, $params, false, $down);

        self::assertStringNotContainsString('passed', (string) $response->getBody());
        self::assertSame(200, $response->getStatusCode());
        self::assertStringContainsString($code, (string) $response->getBody());
    }

    private function saysInTheSpanWhyItRefused(): void
    {
        $exporter = new InMemoryExporter();
        $scope = Configurator::create()->withTracerProvider(new TracerProvider(new SimpleSpanProcessor($exporter)))->activate();
        try {
            $this->asked(new \ArrayObject(), 'tools/call', ['name' => 'plain'], false);
        } finally {
            $scope->detach();
        }
        // The refusal has status 200, and the span still says why.
        $span = array_last($exporter->getSpans());
        self::assertInstanceOf(SpanDataInterface::class, $span);
        self::assertSame(ZitadelErrorCode::PermissionMissing->value, $span->getAttributes()->get(ZitadelAttributes::ERROR_CODE));
    }

    private function refusesAnExpressionOutsideTheSubset(): void
    {
        self::assertSame(500, $this->asked(new \ArrayObject(), 'tools/call', ['name' => 'bad'])->getStatusCode());
    }

    private function doesNotAskAboutPing(): void
    {
        self::assertSame('passed', (string) $this->asked(new \ArrayObject(), 'ping', [], false)->getBody());
    }

    /** @param array<array-key, mixed> $case */
    private function evaluatesAsTheVector(string $expression, array $case): void
    {
        $file = self::COAZ;
        $token = Json::object((string) json_encode($file['token'])) ?? [];
        $params = Json::object((string) json_encode($file['params'])) ?? [];
        $result = new ZitadelCelSubset()->evaluate($expression, $token, $params);

        self::assertSame(($case['absent'] ?? false) !== true, $result['present']);
        if ($result['present']) {
            self::assertSame(json_encode($case['value']), json_encode($result['value']));
        }
    }

    private function refusesTheExpression(string $expression): void
    {
        $file = self::COAZ;
        $token = Json::object((string) json_encode($file['token'])) ?? [];
        $params = Json::object((string) json_encode($file['params'])) ?? [];
        $this->throws(ZitadelConfigInvalidException::class, static fn() => new ZitadelCelSubset()->evaluate($expression, $token, $params));
    }

    private function listsNoMappedEntryWithoutAToken(string $method, string $member, string $key): void
    {
        $response = $this->ask($this->server($this->catalog()), $this->guard($this->decider(), listing: true), null, $method);

        self::assertSame(200, $response->getStatusCode());
        foreach (self::listed($response, $member, $key) as $name) {
            self::assertContains($name, ['plain', 'public', 'doc://plain', 'doc://public']);
        }
    }
}
