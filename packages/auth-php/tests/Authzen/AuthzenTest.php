<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Authzen;

use PHPUnit\Framework\Attributes\DataProvider;
use Psr\Http\Message\RequestInterface;
use Psr\Http\Message\ResponseInterface;
use Zitadel\Auth\Authzen\ZitadelAuthZenDecider;
use Zitadel\Auth\Authzen\ZitadelEntity;
use Zitadel\Auth\Authzen\ZitadelEvaluation;
use Zitadel\Auth\Authzen\ZitadelIdEncoding;
use Zitadel\Auth\Dialect\ZitadelV4Dialect;
use Zitadel\Auth\Failure\ZitadelAuthException;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Failure\ZitadelServerRefusedException;
use Zitadel\Auth\Jose\ZitadelClaims;
use Zitadel\Auth\Permission\ZitadelAction;
use Zitadel\Auth\Permission\ZitadelObjectRef;
use Zitadel\Auth\Permission\ZitadelQuestion;
use Zitadel\Auth\Port\ZitadelHttpClient;
use Zitadel\Auth\Testkit\ZitadelFakeIssuer;
use Zitadel\Auth\Tests\AuthTestCase;
use Zitadel\Auth\Tests\DpopKeys;
use Zitadel\Auth\Tests\DpopServer;
use Zitadel\Auth\ZitadelAuth;
use Zitadel\Auth\ZitadelAuthOptions;

final class AuthzenTest extends AuthTestCase
{
    private const string PDP = 'https://issuer.example.com';
    private const string ONE = '/access/v1/evaluation';
    private const string ALL = '/access/v1/evaluations';

    #[\Override]
    protected function setUp(): void
    {
        parent::setUp();
        $this->issuer->answer('/token', ['access_token' => 'svc', 'token_type' => 'Bearer']);
    }

    public function testAsksOneQuestionAndReadsTheDecision(): void
    {
        $this->issuer->answer(self::ONE, ['decision' => true]);
        $decider = new ZitadelAuthZenDecider($this->auth(), self::PDP, idEncoding: ZitadelIdEncoding::OpenFga);

        self::assertSame([true], array_column($decider->evaluate([$this->question('a:b c')]), 'allowed'));
        self::assertSame(self::ONE, array_last($this->issuer->requests)?->getUri()->getPath());
    }

    public function testAsksSeveralQuestionsInOneCall(): void
    {
        $this->issuer->answer(self::ALL, ['evaluations' => [['decision' => true], ['decision' => false]]]);
        $decider = new ZitadelAuthZenDecider($this->auth(), self::PDP);

        self::assertSame([true, false], array_column($decider->evaluate([$this->question('a'), $this->question('b')]), 'allowed'));
        self::assertSame(self::ALL, array_last($this->issuer->requests)?->getUri()->getPath());
    }

    public function testSendsTheServiceToken(): void
    {
        $this->issuer->answer(self::ONE, ['decision' => true]);
        $decider = new ZitadelAuthZenDecider($this->auth(), self::PDP, idEncoding: ZitadelIdEncoding::OpenFga);

        $decider->evaluate([$this->question('a')]);

        self::assertSame('Bearer svc', array_last($this->issuer->requests)?->getHeaderLine('Authorization'));
    }

    public function testEncodesIdsForOpenFga(): void
    {
        $this->issuer->answer(self::ONE, ['decision' => true]);
        $decider = new ZitadelAuthZenDecider($this->auth(), self::PDP, idEncoding: ZitadelIdEncoding::OpenFga);

        $decider->evaluate([$this->question('a:b c')]);

        self::assertStringContainsString('"id":"a%3Ab%20c"', (string) array_last($this->issuer->requests)?->getBody());
    }

    public function testAsksOneByOneWhereTheServerHasNoPluralAddress(): void
    {
        $this->issuer->answer(self::ONE, ['decision' => true]);
        $this->issuer->answer(self::ALL, [], 404);
        $decider = new ZitadelAuthZenDecider($this->auth(), self::PDP);

        self::assertSame([true, true], array_column($decider->evaluate([$this->question('a'), $this->question('b')]), 'allowed'));
        self::assertCount(3, array_filter($this->issuer->requests, static fn($r): bool => str_starts_with($r->getUri()->getPath(), '/access/')));
    }

    public function testReadsAYesAndThenANoAsARefusalOfTheRest(): void
    {
        $this->issuer->answer(self::ALL, ['evaluations' => [['decision' => true], ['decision' => false]]]);
        $decider = new ZitadelAuthZenDecider($this->auth(), self::PDP);

        $three = $decider->evaluate([$this->question('1'), $this->question('2'), $this->question('3')]);

        self::assertSame([true, false, false], array_column($three, 'allowed'));
    }

    public function testFailsOnAnythingButABooleanDecision(): void
    {
        $this->issuer->answer(self::ALL, ['evaluations' => [['decision' => 'true'], ['decision' => true]]]);
        $this->assertNoAnswer(new ZitadelAuthZenDecider($this->auth(), self::PDP), [$this->question('a'), $this->question('b')], 'a text');
    }

    /** @return iterable<string, array{array<string, mixed>|null, int}> */
    public static function failClosedProvider(): iterable
    {
        yield 'fails closed for status 500' => [['decision' => true], 500];
        yield 'fails closed for a redirect' => [['decision' => true], 302];
        yield 'fails closed for status 201' => [['decision' => true], 201];
        yield 'fails closed for no decision' => [[], 200];
        yield 'fails closed for a text as the decision' => [['decision' => 'true'], 200];
    }

    /** @param array<string, mixed> $body */
    #[DataProvider('failClosedProvider')]
    public function testFailsClosedForTheAnswer(array $body, int $status): void
    {
        $this->issuer->answer(self::ONE, $body, $status);

        $this->assertNoAnswer(new ZitadelAuthZenDecider($this->auth(), self::PDP), [$this->question('a')], 'the answer');
    }

    /** @return iterable<string, array{list<bool>}> */
    public static function longerAnswerProvider(): iterable
    {
        yield 'refuses the longer answer [true,true,false]' => [[true, true, false]];
        yield 'refuses the longer answer [true,true,true]' => [[true, true, true]];
    }

    /** @param list<bool> $decisions */
    #[DataProvider('longerAnswerProvider')]
    public function testRefusesTheLongerAnswer(array $decisions): void
    {
        $this->issuer->answer(self::ALL, ['evaluations' => array_map(static fn(bool $decision): array => ['decision' => $decision], $decisions)]);
        $this->expectException(ZitadelServerRefusedException::class);

        new ZitadelAuthZenDecider($this->auth(), self::PDP)->evaluate([$this->question('a'), $this->question('b')]);
    }

    public function testLimitsTheNumberOfQuestionsAndRequiresHttps(): void
    {
        try {
            new ZitadelAuthZenDecider($this->auth(), self::PDP, maxEvaluations: 1)->evaluate([$this->question('a'), $this->question('b')]);
            self::fail('Accepted too many questions.');
        } catch (ZitadelConfigInvalidException) {
            $this->addToAssertionCount(1);
        }
        $this->expectException(ZitadelConfigInvalidException::class);

        new ZitadelAuthZenDecider($this->auth(), 'http://pdp.example.com');
    }

    /** @return iterable<string, array{array<string, mixed>}> */
    public static function refusedEvaluationsProvider(): iterable
    {
        yield 'fails on the answer {"evaluations":[]}' => [['evaluations' => []]];
    }

    /** @param array<string, mixed> $answer */
    #[DataProvider('refusedEvaluationsProvider')]
    public function testFailsOnTheAnswer(array $answer): void
    {
        $this->issuer->answer(self::ALL, $answer);
        $this->expectException(ZitadelServerRefusedException::class);

        new ZitadelAuthZenDecider($this->auth(), self::PDP)->evaluate([$this->question('a'), $this->question('b')]);
    }

    public function testTakesAShortAnswerThatEndsWithANoOnlyForMcpCalls(): void
    {
        $this->issuer->answer(self::ALL, ['evaluations' => [['decision' => false]]]);
        $decider = new ZitadelAuthZenDecider($this->auth(), self::PDP);

        $two = $decider->evaluate([$this->question('a'), $this->question('b')]);

        self::assertSame([false, false], array_column($two, 'allowed'));
        self::assertStringContainsString('"deny_on_first_deny"', (string) array_last($this->issuer->requests)?->getBody());
    }

    public function testAsksForEveryAnswerOfADecision(): void
    {
        $this->issuer->answer(self::ALL, ['evaluations' => [['decision' => true], ['decision' => false]]]);
        $decider = new ZitadelAuthZenDecider($this->auth(), self::PDP);
        $question = $this->asked();

        self::assertSame([true, false], array_column($decider->decide([$question, $question]), 'allowed'));
        self::assertStringContainsString('"execute_all"', (string) array_last($this->issuer->requests)?->getBody());
    }

    public function testRefusesAShortAnswerToADecision(): void
    {
        $this->issuer->answer(self::ALL, ['evaluations' => [['decision' => false]]]);
        $question = $this->asked();
        $this->expectException(ZitadelServerRefusedException::class);

        new ZitadelAuthZenDecider($this->auth(), self::PDP)->decide([$question, $question]);
    }

    public function testFailsWithoutADecisionPoint(): void
    {
        $this->expectException(ZitadelAuthException::class);

        new ZitadelAuthZenDecider($this->auth())->evaluate([$this->question('a')]);
    }

    /** @return iterable<string, array{string, string}> */
    public static function discoveryProvider(): iterable
    {
        yield 'finds the endpoints of https://a.example' => ['', self::PDP];
        yield 'finds the endpoints of /tenant1' => ['/tenant1', self::PDP . '/tenant1'];
        yield 'finds the endpoints of /tenant1/' => ['/tenant1/', self::PDP . '/tenant1/'];
    }

    #[DataProvider('discoveryProvider')]
    public function testFindsTheEndpointsOf(string $path, string $named): void
    {
        $this->discoverable($path, $named);
        $this->issuer->answer(self::ONE, ['decision' => true]);

        self::assertTrue(new ZitadelAuthZenDecider($this->auth())->evaluate([$this->question('1')])[0]->allowed);
    }

    /** @return iterable<string, array{string}> */
    public static function refusedMetadataProvider(): iterable
    {
        yield 'refuses the metadata of another host' => ['https://other.example.com'];
    }

    #[DataProvider('refusedMetadataProvider')]
    public function testRefusesTheMetadata(string $named): void
    {
        $this->discoverable('', $named);
        $this->expectException(ZitadelConfigInvalidException::class);

        new ZitadelAuthZenDecider($this->auth())->evaluate([$this->question('1')]);
    }

    /** @return iterable<string, array{string}> */
    public static function refusedEndpointProvider(): iterable
    {
        yield 'refuses the endpoint http://localhost:x@evil.example.com' => ['http://localhost:x@evil.example.com'];
        yield 'refuses the endpoint https://a@pdp.example' => ['https://a@pdp.example'];
    }

    #[DataProvider('refusedEndpointProvider')]
    public function testRefusesTheEndpoint(string $address): void
    {
        $this->expectException(ZitadelConfigInvalidException::class);

        new ZitadelAuthZenDecider($this->auth(), $address);
    }

    public function testRefusesAnOverHttpDecisionPoint(): void
    {
        $this->discoverable('', self::PDP, 'http://issuer.example.com' . self::ONE);
        $this->expectException(ZitadelConfigInvalidException::class);

        new ZitadelAuthZenDecider($this->auth())->evaluate([$this->question('1')]);
    }

    /** @return iterable<string, array{string}> */
    public static function tooLongProvider(): iterable
    {
        yield 'refuses an answer that is more after the answer' => ['more after the answer'];
        yield 'refuses an answer that is too large' => ['too large'];
        yield 'refuses an answer that is cut off' => ['cut off'];
    }

    #[DataProvider('tooLongProvider')]
    public function testAnAnswerThatIsTooLongIsNoAnswer(string $name): void
    {
        $body = match ($name) {
            'more after the answer' => '{"decision":true}{"decision":false}',
            'too large' => '{"decision":true,"context":"' . str_repeat('a', 2 << 20) . '"}',
            default => '{"decision":true}' . str_repeat(' ', 2 << 20) . 'x',
        };
        $client = new readonly class ($this->issuer, $body) implements \Psr\Http\Client\ClientInterface {
            public function __construct(private ZitadelFakeIssuer $issuer, private string $body) {}

            #[\Override]
            public function sendRequest(RequestInterface $request): ResponseInterface
            {
                return str_starts_with($request->getUri()->getPath(), '/access/')
                    ? new \Nyholm\Psr7\Response(200, [], $this->body)
                    : $this->issuer->sendRequest($request);
            }
        };
        $auth = new \Zitadel\Auth\ZitadelAuth(
            $this->config(),
            ZitadelHttpClient::from($client, $this->factory),
            $this->cache,
            new ZitadelAuthOptions(clock: $this->clock),
        );
        $this->assertNoAnswer(new ZitadelAuthZenDecider($auth, self::PDP), [$this->question('a')], $name);
    }

    public function testAsksForEveryAnswer(): void
    {
        $this->issuer->answer(self::ALL, ['evaluations' => [['decision' => true], ['decision' => false]]]);
        $decider = new ZitadelAuthZenDecider($this->auth(), self::PDP);

        $answers = $decider->evaluateAll([$this->question('a'), $this->question('b')]);

        self::assertSame([true, false], array_column($answers, 'allowed'));
        self::assertStringContainsString('"execute_all"', (string) array_last($this->issuer->requests)?->getBody());
    }

    /** @param list<ZitadelEvaluation> $questions */
    private function assertNoAnswer(ZitadelAuthZenDecider $decider, array $questions, string $name): void
    {
        try {
            $decider->evaluate($questions);
            self::fail('There was an answer: ' . $name);
        } catch (ZitadelAuthException) {
            $this->addToAssertionCount(1);
        }
    }

    private function discoverable(string $path, string $named, string $endpoint = self::PDP . self::ONE): void
    {
        $this->issuer = new ZitadelFakeIssuer($this->factory, $this->factory, self::PDP . $path);
        $this->cache = new \Zitadel\Auth\Port\ZitadelMemoryCache(clock: $this->clock);
        $base = rtrim($path, '/');
        $issuer = $this->issuer->issuer->value;
        $this->issuer->answer($base . '/.well-known/openid-configuration', [
            'issuer' => $issuer,
            'token_endpoint' => rtrim($issuer, '/') . '/token',
        ]);
        $this->issuer->answer($base . '/token', ['access_token' => 'svc', 'token_type' => 'Bearer']);
        $this->issuer->answer('/token', ['access_token' => 'svc', 'token_type' => 'Bearer']);
        $this->issuer->answer('/.well-known/authzen-configuration' . $base, [
            'policy_decision_point' => $named,
            'access_evaluation_endpoint' => $endpoint,
        ]);
    }

    private function asked(): ZitadelQuestion
    {
        return new ZitadelQuestion(
            new ZitadelV4Dialect()->principal(new ZitadelClaims(['sub' => 'ada'])),
            new ZitadelAction('read'),
            new ZitadelObjectRef('doc', '1'),
        );
    }

    private function question(string $id): ZitadelEvaluation
    {
        return new ZitadelEvaluation(new ZitadelEntity('identity', 'ada'), 'read', new ZitadelEntity('doc', $id));
    }

    public function testSendsTheDPoPSchemeAndAProof(): void
    {
        $server = new DpopServer(static fn(RequestInterface $request): ResponseInterface => str_ends_with($request->getUri()->getPath(), '/token')
            ? DpopServer::json(['access_token' => 'at', 'token_type' => 'DPoP'])
            : DpopServer::json(['decision' => true]));
        $auth = new ZitadelAuth(
            $this->config(),
            ZitadelHttpClient::from($server, $this->factory),
            $this->cache,
            new ZitadelAuthOptions(clock: $this->clock, serverMetadata: DpopServer::metadata($this->issuer->issuer), dpop: DpopKeys::es256()),
        );
        $decider = new ZitadelAuthZenDecider($auth, self::PDP);

        self::assertTrue($decider->evaluate([$this->question('a')])[0]->allowed);
        $asked = array_last($server->requests);
        self::assertNotNull($asked);
        self::assertSame('DPoP at', $asked->getHeaderLine('Authorization'));
        self::assertNotSame('', $asked->getHeaderLine('DPoP'));
    }
}
