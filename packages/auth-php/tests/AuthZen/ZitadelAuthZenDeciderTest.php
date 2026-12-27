<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\AuthZen;

use PHPUnit\Framework\Attributes\TestWith;
use Zitadel\Auth\AuthZen\ZitadelAuthZenDecider;
use Zitadel\Auth\AuthZen\ZitadelEntity;
use Zitadel\Auth\AuthZen\ZitadelEvaluation;
use Zitadel\Auth\AuthZen\ZitadelIdEncoding;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Failure\ZitadelServerRefusedException;
use Zitadel\Auth\Testkit\ZitadelFakeIssuer;
use Zitadel\Auth\Tests\AuthTestCase;

final class ZitadelAuthZenDeciderTest extends AuthTestCase
{
    private const string PDP = 'https://issuer.example.com';

    public function testAsksOneQuestionWithTheServiceToken(): void
    {
        $this->issuer->answer('/token', ['access_token' => 'svc', 'token_type' => 'Bearer']);
        $this->issuer->answer('/access/v1/evaluation', ['decision' => true]);
        $decider = new ZitadelAuthZenDecider($this->auth(), self::PDP, idEncoding: ZitadelIdEncoding::OpenFga);
        $answers = $decider->evaluate([$this->question('a:b')]);
        $sent = array_last($this->issuer->requests);

        self::assertTrue($answers[0]->allowed);
        self::assertSame('Bearer svc', $sent?->getHeaderLine('Authorization'));
        self::assertStringContainsString('"id":"a%3Ab"', (string) $sent->getBody());
    }

    public function testTakesAShortListThatEndsWithARefusal(): void
    {
        $this->issuer->answer('/token', ['access_token' => 'svc', 'token_type' => 'Bearer']);
        $this->issuer->answer('/access/v1/evaluations', ['evaluations' => [['decision' => true], ['decision' => false]]]);
        $decider = new ZitadelAuthZenDecider($this->auth(), self::PDP);

        $answers = $decider->evaluate([$this->question('1'), $this->question('2'), $this->question('3')]);

        self::assertSame([true, false, false], array_column($answers, 'allowed'));
        self::assertStringContainsString('"deny_on_first_deny"', (string) array_last($this->issuer->requests)?->getBody());
    }

    public function testRefusesAShortListOfAnswers(): void
    {
        $this->issuer->answer('/token', ['access_token' => 'svc', 'token_type' => 'Bearer']);
        $this->issuer->answer('/access/v1/evaluations', ['evaluations' => [['decision' => true]]]);
        $this->expectException(ZitadelServerRefusedException::class);

        new ZitadelAuthZenDecider($this->auth(), self::PDP)->evaluate([$this->question('1'), $this->question('2')]);
    }

    public function testRefusesAnAnswerWithoutADecision(): void
    {
        $this->issuer->answer('/token', ['access_token' => 'svc', 'token_type' => 'Bearer']);
        $this->issuer->answer('/access/v1/evaluation', ['decision' => 'true']);
        $this->expectException(ZitadelServerRefusedException::class);

        new ZitadelAuthZenDecider($this->auth(), self::PDP)->evaluate([$this->question('1')]);
    }

    public function testRefusesPlainHttp(): void
    {
        $this->expectException(ZitadelConfigInvalidException::class);

        new ZitadelAuthZenDecider($this->auth(), 'http://pdp.example.com');
    }

    #[TestWith([''])]
    #[TestWith(['/tenant1'])]
    #[TestWith(['/tenant1/'])]
    public function testPutsTheWellKnownPartBeforeThePathOfTheIssuer(string $path): void
    {
        $this->issuer = new ZitadelFakeIssuer($this->factory, $this->factory, 'https://issuer.example.com' . $path);
        $this->discoverable($path, 'https://issuer.example.com' . $path);
        $this->issuer->answer('/access/v1/evaluation', ['decision' => true]);

        $answers = new ZitadelAuthZenDecider($this->auth())->evaluate([$this->question('1')]);

        self::assertTrue($answers[0]->allowed);
    }

    public function testRefusesTheConfigurationOfAnotherDecisionPoint(): void
    {
        $this->discoverable('', 'https://other.example.com');
        $this->expectException(ZitadelConfigInvalidException::class);

        new ZitadelAuthZenDecider($this->auth())->evaluate([$this->question('1')]);
    }

    private function discoverable(string $path, string $named): void
    {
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
            'access_evaluation_endpoint' => 'https://issuer.example.com/access/v1/evaluation',
        ]);
    }

    private function question(string $id): ZitadelEvaluation
    {
        return new ZitadelEvaluation(new ZitadelEntity('identity', 'u'), 'read', new ZitadelEntity('order', $id));
    }
}
