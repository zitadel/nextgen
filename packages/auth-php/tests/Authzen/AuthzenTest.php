<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Authzen;

use PHPUnit\Framework\Attributes\DataProvider;
use PHPUnit\Framework\Attributes\TestWith;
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

    /** @param \Closure(self): void $case */
    #[DataProvider('evaluations')]
    public function testEvaluate(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure(self): void}> */
    public static function evaluations(): iterable
    {
        yield 'one question' => [static function (self $t): void {
            $t->issuer->answer(self::ONE, ['decision' => true]);
            $decider = new ZitadelAuthZenDecider($t->auth(), self::PDP, idEncoding: ZitadelIdEncoding::OpenFga);
            self::assertTrue($decider->evaluate([$t->question('a:b c')])[0]->allowed);
        }];
        yield 'the service token is sent' => [static function (self $t): void {
            $t->issuer->answer(self::ONE, ['decision' => true]);
            $decider = new ZitadelAuthZenDecider($t->auth(), self::PDP, idEncoding: ZitadelIdEncoding::OpenFga);
            $decider->evaluate([$t->question('a')]);
            self::assertSame('Bearer svc', array_last($t->issuer->requests)?->getHeaderLine('Authorization'));
        }];
        yield 'the id is encoded' => [static function (self $t): void {
            $t->issuer->answer(self::ONE, ['decision' => true]);
            $decider = new ZitadelAuthZenDecider($t->auth(), self::PDP, idEncoding: ZitadelIdEncoding::OpenFga);
            $decider->evaluate([$t->question('a:b c')]);
            self::assertStringContainsString('"id":"a%3Ab%20c"', (string) array_last($t->issuer->requests)?->getBody());
        }];
        yield 'two questions' => [static function (self $t): void {
            $t->issuer->answer(self::ALL, ['evaluations' => [['decision' => true], ['decision' => false]]]);
            $decider = new ZitadelAuthZenDecider($t->auth(), self::PDP);
            self::assertSame([true, false], array_column($decider->evaluate([$t->question('a'), $t->question('b')]), 'allowed'));
        }];
        yield 'two questions go to the batch address' => [static function (self $t): void {
            $t->issuer->answer(self::ALL, ['evaluations' => [['decision' => true], ['decision' => false]]]);
            $decider = new ZitadelAuthZenDecider($t->auth(), self::PDP);
            $decider->evaluate([$t->question('a'), $t->question('b')]);
            self::assertSame(self::ALL, array_last($t->issuer->requests)?->getUri()->getPath());
        }];
        yield 'a short list that ends with a refusal is complete' => [static function (self $t): void {
            $t->issuer->answer(self::ALL, ['evaluations' => [['decision' => true], ['decision' => false]]]);
            $decider = new ZitadelAuthZenDecider($t->auth(), self::PDP);
            $three = $decider->evaluate([$t->question('1'), $t->question('2'), $t->question('3')]);
            self::assertSame([true, false, false], array_column($three, 'allowed'));
        }];
        yield 'it stops at the first refusal' => [static function (self $t): void {
            $t->issuer->answer(self::ALL, ['evaluations' => [['decision' => true], ['decision' => false]]]);
            $decider = new ZitadelAuthZenDecider($t->auth(), self::PDP);
            $decider->evaluate([$t->question('a'), $t->question('b')]);
            self::assertStringContainsString('"deny_on_first_deny"', (string) array_last($t->issuer->requests)?->getBody());
        }];
        yield 'without the batch address each is answered' => [static function (self $t): void {
            $t->issuer->answer(self::ONE, ['decision' => true]);
            $t->issuer->answer(self::ALL, [], 404);
            $decider = new ZitadelAuthZenDecider($t->auth(), self::PDP);
            self::assertSame([true, true], array_column($decider->evaluate([$t->question('a'), $t->question('b')]), 'allowed'));
        }];
        yield 'without the batch address one is asked at a time' => [static function (self $t): void {
            $t->issuer->answer(self::ONE, ['decision' => true]);
            $t->issuer->answer(self::ALL, [], 404);
            $decider = new ZitadelAuthZenDecider($t->auth(), self::PDP);
            $decider->evaluate([$t->question('a'), $t->question('b')]);
            self::assertCount(3, array_filter($t->issuer->requests, static fn($r): bool => str_starts_with($r->getUri()->getPath(), '/access/')));
        }];
    }

    /** @param \Closure(self): void $case */
    #[DataProvider('closed')]
    public function testEvaluateFailsClosed(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure(self): void}> */
    public static function closed(): iterable
    {
        yield 'an error status' => [static function (self $t): void {
            $t->issuer->answer(self::ONE, ['decision' => true], 500);
            $t->assertNoAnswer(new ZitadelAuthZenDecider($t->auth(), self::PDP), [$t->question('a')], 'an error status');
        }];
        yield 'a redirect' => [static function (self $t): void {
            $t->issuer->answer(self::ONE, ['decision' => true], 302);
            $t->assertNoAnswer(new ZitadelAuthZenDecider($t->auth(), self::PDP), [$t->question('a')], 'a redirect');
        }];
        yield 'no decision' => [static function (self $t): void {
            $t->issuer->answer(self::ONE, [], 200);
            $t->assertNoAnswer(new ZitadelAuthZenDecider($t->auth(), self::PDP), [$t->question('a')], 'no decision');
        }];
        yield 'a text as decision' => [static function (self $t): void {
            $t->issuer->answer(self::ONE, ['decision' => 'true'], 200);
            $t->assertNoAnswer(new ZitadelAuthZenDecider($t->auth(), self::PDP), [$t->question('a')], 'a text as decision');
        }];
        yield 'an empty list of answers' => [static function (self $t): void {
            $t->issuer->answer(self::ALL, ['evaluations' => []]);
            $t->expectException(ZitadelServerRefusedException::class);
            new ZitadelAuthZenDecider($t->auth(), self::PDP)->evaluate([$t->question('a'), $t->question('b')]);
        }];
        yield 'a longer answer that ends with a no' => [static function (self $t): void {
            $t->issuer->answer(self::ALL, ['evaluations' => [['decision' => true], ['decision' => true], ['decision' => false]]]);
            $t->expectException(ZitadelServerRefusedException::class);
            new ZitadelAuthZenDecider($t->auth(), self::PDP)->evaluate([$t->question('a'), $t->question('b')]);
        }];
        yield 'a longer answer that is all yes' => [static function (self $t): void {
            $t->issuer->answer(self::ALL, ['evaluations' => [['decision' => true], ['decision' => true], ['decision' => true]]]);
            $t->expectException(ZitadelServerRefusedException::class);
            new ZitadelAuthZenDecider($t->auth(), self::PDP)->evaluate([$t->question('a'), $t->question('b')]);
        }];
        yield 'status 201' => [static function (self $t): void {
            $t->issuer->answer(self::ONE, ['decision' => true], 201);
            $t->assertNoAnswer(new ZitadelAuthZenDecider($t->auth(), self::PDP), [$t->question('a')], 'status 201');
        }];
        yield 'too many questions' => [static function (self $t): void {
            $t->expectException(ZitadelConfigInvalidException::class);
            new ZitadelAuthZenDecider($t->auth(), self::PDP, maxEvaluations: 1)->evaluate([$t->question('a'), $t->question('b')]);
        }];
        yield 'a plain address' => [static function (self $t): void {
            $t->expectException(ZitadelConfigInvalidException::class);
            new ZitadelAuthZenDecider($t->auth(), 'http://pdp.example.com');
        }];
    }

    /** @param \Closure(self): void $case */
    #[DataProvider('decisions')]
    public function testDecideAsksForEveryAnswerAndFindsTheDecisionPoint(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure(self): void}> */
    public static function decisions(): iterable
    {
        yield 'every answer' => [static function (self $t): void {
            $t->issuer->answer(self::ALL, ['evaluations' => [['decision' => true], ['decision' => false]]]);
            $decider = new ZitadelAuthZenDecider($t->auth(), self::PDP);
            $question = $t->asked();
            self::assertSame([true, false], array_column($decider->decide([$question, $question]), 'allowed'));
        }];
        yield 'it asks to execute all' => [static function (self $t): void {
            $t->issuer->answer(self::ALL, ['evaluations' => [['decision' => true], ['decision' => false]]]);
            $decider = new ZitadelAuthZenDecider($t->auth(), self::PDP);
            $question = $t->asked();
            $decider->decide([$question, $question]);
            self::assertStringContainsString('"execute_all"', (string) array_last($t->issuer->requests)?->getBody());
        }];
        yield 'a short answer is refused' => [static function (self $t): void {
            $t->issuer->answer(self::ALL, ['evaluations' => [['decision' => false]]]);
            $question = $t->asked();
            $t->expectException(ZitadelServerRefusedException::class);
            new ZitadelAuthZenDecider($t->auth(), self::PDP)->decide([$question, $question]);
        }];
        yield 'a refusal ends an evaluation' => [static function (self $t): void {
            $t->issuer->answer(self::ALL, ['evaluations' => [['decision' => false]]]);
            $two = (new ZitadelAuthZenDecider($t->auth(), self::PDP))->evaluate([$t->question('a'), $t->question('b')]);
            self::assertSame([false, false], array_column($two, 'allowed'));
        }];
        yield 'an evaluation stops at the first refusal' => [static function (self $t): void {
            $t->issuer->answer(self::ALL, ['evaluations' => [['decision' => false]]]);
            (new ZitadelAuthZenDecider($t->auth(), self::PDP))->evaluate([$t->question('a'), $t->question('b')]);
            self::assertStringContainsString('"deny_on_first_deny"', (string) array_last($t->issuer->requests)?->getBody());
        }];
        yield 'no configuration of a decision point' => [static function (self $t): void {
            // The fake issuer serves no configuration of a decision point.
            $t->expectException(ZitadelAuthException::class);
            new ZitadelAuthZenDecider($t->auth())->evaluate([$t->question('a')]);
        }];
    }

    /** @param \Closure(self): void $case */
    #[DataProvider('discoveries')]
    public function testDiscoveryOfTheDecisionPoint(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure(self): void}> */
    public static function discoveries(): iterable
    {
        yield 'an issuer at the root' => [static function (self $t): void {
            // The well-known part goes between the host and the path of the issuer (AuthZEN 1.0, 9.2).
            $t->discoverable('', self::PDP . '');
            $t->issuer->answer(self::ONE, ['decision' => true]);
            self::assertTrue(new ZitadelAuthZenDecider($t->auth())->evaluate([$t->question('1')])[0]->allowed);
        }];
        yield 'an issuer with a path' => [static function (self $t): void {
            // The well-known part goes between the host and the path of the issuer (AuthZEN 1.0, 9.2).
            $t->discoverable('/tenant1', self::PDP . '/tenant1');
            $t->issuer->answer(self::ONE, ['decision' => true]);
            self::assertTrue(new ZitadelAuthZenDecider($t->auth())->evaluate([$t->question('1')])[0]->allowed);
        }];
        yield 'a trailing slash' => [static function (self $t): void {
            // The well-known part goes between the host and the path of the issuer (AuthZEN 1.0, 9.2).
            $t->discoverable('/tenant1/', self::PDP . '/tenant1/');
            $t->issuer->answer(self::ONE, ['decision' => true]);
            self::assertTrue(new ZitadelAuthZenDecider($t->auth())->evaluate([$t->question('1')])[0]->allowed);
        }];
        yield 'a plain address' => [static function (self $t): void {
            $t->expectException(ZitadelConfigInvalidException::class);
            new ZitadelAuthZenDecider($t->auth(), 'http://localhost:x@evil.example.com');
        }];
        yield 'a decision point of another host' => [static function (self $t): void {
            $t->discoverable('', 'https://other.example.com');
            $t->expectException(ZitadelConfigInvalidException::class);
            new ZitadelAuthZenDecider($t->auth())->evaluate([$t->question('1')]);
        }];
        yield 'a decision point over http' => [static function (self $t): void {
            $t->discoverable('', self::PDP, 'http://issuer.example.com' . self::ONE);
            $t->expectException(ZitadelConfigInvalidException::class);
            new ZitadelAuthZenDecider($t->auth())->evaluate([$t->question('1')]);
        }];
        yield 'a user name in the address' => [static function (self $t): void {
            $t->expectException(ZitadelConfigInvalidException::class);
            new ZitadelAuthZenDecider($t->auth(), 'https://a@pdp.example');
        }];
    }

    #[DataProvider('tooLong')]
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
            public function sendRequest(\Psr\Http\Message\RequestInterface $request): \Psr\Http\Message\ResponseInterface
            {
                return str_starts_with($request->getUri()->getPath(), '/access/')
                    ? new \Nyholm\Psr7\Response(200, [], $this->body)
                    : $this->issuer->sendRequest($request);
            }
        };
        $auth = new \Zitadel\Auth\ZitadelAuth(
            $this->config(),
            \Zitadel\Auth\Port\ZitadelHttpClient::from($client, $this->factory),
            $this->cache,
            new \Zitadel\Auth\ZitadelAuthOptions(clock: $this->clock),
        );
        $this->assertNoAnswer(new ZitadelAuthZenDecider($auth, self::PDP), [$this->question('a')], $name);
    }

    /** @return iterable<string, array{string}> */
    public static function tooLong(): iterable
    {
        yield 'more after the answer' => ['more after the answer'];
        yield 'too large' => ['too large'];
        yield 'cut off' => ['cut off'];
    }

    #[TestWith(['answers'], 'every answer')]
    #[TestWith(['semantics'], 'it asks to execute all')]
    public function testEvaluateAllAsksForEveryAnswer(string $claim): void
    {
        $this->issuer->answer(self::ALL, ['evaluations' => [['decision' => true], ['decision' => false]]]);
        $decider = new ZitadelAuthZenDecider($this->auth(), self::PDP);

        $answers = $decider->evaluateAll([$this->question('a'), $this->question('b')]);

        if ($claim === 'answers') {
            self::assertSame([true, false], array_column($answers, 'allowed'));
        } else {
            self::assertStringContainsString('"execute_all"', (string) array_last($this->issuer->requests)?->getBody());
        }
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

    public function testABoundTokenGoesWithAProof(): void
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
