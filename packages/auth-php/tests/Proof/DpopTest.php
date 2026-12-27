<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Proof;

use Nyholm\Psr7\Request;
use Nyholm\Psr7\ServerRequest;
use PHPUnit\Framework\Attributes\DataProvider;
use PHPUnit\Framework\TestCase;
use Psr\Http\Message\ServerRequestInterface;
use Zitadel\Auth\Credential\ZitadelAccessToken;
use Zitadel\Auth\Credential\ZitadelSealer;
use Zitadel\Auth\Credential\ZitadelSecret;
use Zitadel\Auth\Failure\ZitadelAuthException;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Failure\ZitadelProofRepeatedException;
use Zitadel\Auth\Failure\ZitadelStoreUnavailableException;
use Zitadel\Auth\Internal\Json;
use Zitadel\Auth\Internal\ProofHeaders;
use Zitadel\Auth\Jose\ZitadelClaims;
use Zitadel\Auth\Jose\ZitadelJwt;
use Zitadel\Auth\Port\ZitadelCacheInterface;
use Zitadel\Auth\Port\ZitadelMemoryCache;
use Zitadel\Auth\Proof\ZitadelDPoPChecker;
use Zitadel\Auth\Proof\ZitadelDPoPSender;
use Zitadel\Auth\Proof\ZitadelReplayGuard;
use Zitadel\Auth\Testkit\ZitadelFixedClock;
use Zitadel\Auth\Tests\DpopKeys;
use Zitadel\Auth\Tests\Vectors;

final class DpopTest extends TestCase
{
    private const string API = 'https://api.example.com/orders';

    #[DataProvider('vectorCases')]
    public function testDPoPVectors(string $name): void
    {
        $case = null;
        foreach (Vectors::cases('dpop') as $label => [$entry]) {
            if ($label === $name) {
                $case = $entry;
            }
        }
        self::assertNotNull($case);
        $clock = self::at(Vectors::number($case['now']));
        $headers = [];
        if (Vectors::text($case['token']) !== '') {
            $headers['Authorization'] = 'DPoP ' . Vectors::text($case['token']);
        }
        if (Vectors::text($case['proof']) !== '') {
            $headers['DPoP'] = Vectors::text($case['proof']);
        }
        $request = new ServerRequest(Vectors::text($case['method']), Vectors::text($case['url']), $headers);
        $jkt = Vectors::text($case['jkt'] ?? '');

        self::assertSame($case['result'], self::outcome(self::checker($clock), $request, self::bound($jkt)));
    }

    /** @return iterable<string, array{string}> */
    public static function vectorCases(): iterable
    {
        foreach (Vectors::cases('dpop') as $name => $_) {
            yield $name => [$name];
        }
    }

    public function testDPoPSender(): void
    {
        $vectors = Vectors::file('dpop');
        $sender = new ZitadelDPoPSender(DpopKeys::vector(), self::at(1_700_000_000));
        self::assertSame($vectors['thumbprint'], $sender->thumbprint);
        self::assertSame('EdDSA', $sender->algorithm);
        $token = new ZitadelAccessToken(Vectors::text($vectors['token']));
        $request = new Request('POST', 'https://API.example.com:443/orders?page=1#x');

        $proven = $sender->prove($request, $token, 'n-1');

        self::assertSame('', $request->getHeaderLine('DPoP'));
        self::assertSame('DPoP ' . Vectors::text($vectors['token']), $proven->getHeaderLine('Authorization'));
        $signed = ZitadelJwt::parse($proven->getHeaderLine('DPoP'));
        $jwk = $signed->header['jwk'] ?? null;
        self::assertIsArray($jwk);
        self::assertSame(['typ', 'alg', 'jwk'], array_keys($signed->header));
        self::assertSame('dpop+jwt', $signed->header['typ']);
        self::assertSame(['kty', 'crv', 'x'], array_keys($jwk));
        self::assertSame(
            ['htm' => 'POST', 'htu' => 'https://api.example.com/orders', 'ath' => $vectors['ath'], 'nonce' => 'n-1'],
            ['htm' => $signed->claims->get('htm'), 'htu' => $signed->claims->get('htu'), 'ath' => $signed->claims->get('ath'), 'nonce' => $signed->claims->get('nonce')],
        );
        // A token request has no token, and each proof has its own ID.
        $again = $sender->prove($request, null);
        $next = ZitadelJwt::parse($again->getHeaderLine('DPoP'))->claims;
        self::assertSame('', $again->getHeaderLine('Authorization'));
        self::assertNull($next->get('ath'));
        self::assertNull($next->get('nonce'));
        self::assertNotSame($signed->claims->get('jti'), $next->get('jti'));
    }

    public function testDPoPTargets(): void
    {
        $sender = new ZitadelDPoPSender(DpopKeys::vector());
        $targets = Vectors::file('dpop')['targets'] ?? null;
        self::assertIsArray($targets);
        foreach ($targets as $target) {
            $target = Json::map($target) ?? [];
            $proven = $sender->prove(new Request('GET', Vectors::text($target['address'])), null);

            self::assertSame($target['htu'], ZitadelJwt::parse($proven->getHeaderLine('DPoP'))->claims->get('htu'));
        }
    }

    public function testDPoPCheckerContract(): void
    {
        $sender = new ZitadelDPoPSender(DpopKeys::es256());
        $checker = self::checker(new ZitadelFixedClock(time()));

        self::assertSame('ok', self::outcome($checker, self::proven($sender), self::bound($sender->thumbprint)));
        self::assertNotSame('ok', self::outcome($checker, new ServerRequest('GET', self::API), self::bound($sender->thumbprint)));
    }

    public function testAProofWorksOnce(): void
    {
        $clock = self::at(1_700_000_000);
        // The client is ahead by the whole window, so the proof stays fresh for two windows.
        $ahead = new ZitadelDPoPSender(DpopKeys::es256(), self::at(1_700_000_300));
        $claims = self::bound($ahead->thumbprint);
        $checker = self::checker($clock);
        $request = self::proven($ahead);
        self::assertNotSame('ok', self::outcome($checker, $request->withMethod('PUT'), $claims));
        // A refused proof is not used up.
        self::assertSame('ok', self::outcome($checker, $request, $claims));

        foreach (['PT0S', 'PT10M'] as $later) {
            $clock->advance(new \DateInterval($later));
            try {
                $checker->check($request, $claims);
                self::fail('A proof passed twice.');
            } catch (ZitadelProofRepeatedException $e) {
                self::assertSame('invalid_dpop_proof', $e->serverError);
            }
        }
        $broken = self::createStub(ZitadelCacheInterface::class);
        $broken->method('addIfAbsent')->willThrowException(ZitadelStoreUnavailableException::because(new \RuntimeException()));
        $down = new ZitadelDPoPChecker(new ZitadelReplayGuard($broken), self::at(1_700_000_300));
        $this->expectException(ZitadelStoreUnavailableException::class);
        $down->check(self::proven($ahead), $claims);
    }

    public function testDPoPNonce(): void
    {
        $clock = self::at(1_700_000_000);
        $sealer = new ZitadelSealer([new ZitadelSecret('0123456789abcdef0123456789abcdef')]);
        $sender = new ZitadelDPoPSender(DpopKeys::es256(), $clock);
        $claims = self::bound($sender->thumbprint);
        $checker = new ZitadelDPoPChecker(self::replay($clock), $clock, nonce: $sealer);
        $ask = static function (string $nonce) use ($checker, $sender, $claims): array {
            try {
                $headers = $checker->check(self::proven($sender, $nonce), $claims);

                return [$headers['DPoP-Nonce'] ?? '', 'ok'];
            } catch (ZitadelAuthException $e) {
                $previous = $e->getPrevious();
                self::assertInstanceOf(ProofHeaders::class, $previous);

                return [$previous->headers['DPoP-Nonce'] ?? '', $e->serverError];
            }
        };

        [$fresh, $name] = $ask('');
        self::assertSame('use_dpop_nonce', $name);
        self::assertNotSame('', $fresh);
        self::assertSame(['', 'ok'], $ask($fresh));
        self::assertSame('use_dpop_nonce', $ask('forged')[1]);
        // An old nonce still passes, and the answer brings the next one.
        $clock->advance(new \DateInterval('PT3M'));
        [$next, $name] = $ask($fresh);
        self::assertSame('ok', $name);
        self::assertNotSame('', $next);
        $clock->advance(new \DateInterval('PT3M'));
        [$next, $name] = $ask($fresh);
        self::assertSame('use_dpop_nonce', $name);
        self::assertNotSame('', $next);
    }

    public function testAProofNeedsOneTokenOfTheDPoPScheme(): void
    {
        $sender = new ZitadelDPoPSender(DpopKeys::es256());
        $claims = self::bound($sender->thumbprint);
        $checker = self::checker(new ZitadelFixedClock(time()));
        $request = self::proven($sender);
        $changed = [
            'two proofs' => $request->withAddedHeader('DPoP', $request->getHeaderLine('DPoP')),
            'bearer' => $request->withHeader('Authorization', 'Bearer at'),
            'no token' => $request->withoutHeader('Authorization'),
            'two tokens' => $request->withAddedHeader('Authorization', 'DPoP at'),
            'no host' => $request->withUri($request->getUri()->withHost(''), true),
        ];
        foreach ($changed as $name => $one) {
            self::assertNotSame('ok', self::outcome($checker, $one, $claims), $name);
        }
        self::assertNotSame('ok', self::outcome($checker, $request, new ZitadelClaims(['cnf' => 'x'])));
    }

    public function testDPoPConfiguration(): void
    {
        $clock = new ZitadelFixedClock(time());
        $replay = self::replay($clock);
        $refused = function (\Closure $job, string $name): void {
            try {
                $job();
                self::fail($name);
            } catch (ZitadelConfigInvalidException) {
                $this->addToAssertionCount(1);
            }
        };
        $refused(static fn() => new ZitadelDPoPChecker($replay, $clock, window: new \DateInterval('PT6M')), 'wide window');
        $refused(static fn() => new ZitadelDPoPChecker($replay, $clock, window: new \DateInterval('PT0S')), 'no window');
        foreach ([['none'], ['HS256'], []] as $algorithms) {
            $refused(static fn() => new ZitadelDPoPChecker($replay, $clock, $algorithms), 'algorithms');
        }
        $checker = new ZitadelDPoPChecker($replay, $clock, ['ES256'], allowBearer: true);
        self::assertTrue($checker->allowsBearer());
        self::assertTrue($checker->bindsKey());
        self::assertSame(['ES256'], $checker->algorithms());
        // The key of the vectors signs with EdDSA.
        $sender = new ZitadelDPoPSender(DpopKeys::vector(), $clock);
        self::assertNotSame('ok', self::outcome($checker, self::proven($sender), self::bound($sender->thumbprint)));
        $refused(static fn() => new ZitadelDPoPSender(DpopKeys::ec('secp384r1', 'ES384')), 'ES384');
        $refused(static fn() => new ZitadelDPoPSender(DpopKeys::ec('secp384r1', 'ES256')), 'wrong curve');
    }

    /** `ok`, or the error name that a challenge would carry. */
    private static function outcome(ZitadelDPoPChecker $checker, ServerRequestInterface $request, ZitadelClaims $claims): ?string
    {
        try {
            $checker->check($request, $claims);

            return 'ok';
        } catch (ZitadelAuthException $e) {
            return $e->serverError;
        }
    }

    private static function at(int $time): ZitadelFixedClock
    {
        return new ZitadelFixedClock($time);
    }

    private static function replay(ZitadelFixedClock $clock): ZitadelReplayGuard
    {
        return new ZitadelReplayGuard(new ZitadelMemoryCache(clock: $clock));
    }

    private static function checker(ZitadelFixedClock $clock): ZitadelDPoPChecker
    {
        return new ZitadelDPoPChecker(self::replay($clock), $clock);
    }

    private static function bound(string $jkt): ZitadelClaims
    {
        return new ZitadelClaims($jkt === '' ? [] : ['cnf' => ['jkt' => $jkt]]);
    }

    /** A request with a fresh proof. */
    private static function proven(ZitadelDPoPSender $sender, ?string $nonce = null): ServerRequestInterface
    {
        $proven = $sender->prove(new ServerRequest('GET', self::API), new ZitadelAccessToken('at'), $nonce);
        self::assertInstanceOf(ServerRequestInterface::class, $proven);

        return $proven;
    }
}
