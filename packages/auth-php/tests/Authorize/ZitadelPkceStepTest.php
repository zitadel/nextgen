<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Authorize;

use PHPUnit\Framework\TestCase;
use Random\CryptoSafeEngine;
use Random\Engine\Secure;
use Zitadel\Auth\Authorize\ZitadelAuthorizeRequest;
use Zitadel\Auth\Authorize\ZitadelPkceStep;
use Zitadel\Auth\Tests\Vectors;

final class ZitadelPkceStepTest extends TestCase
{
    public function testSendsTheHashOfANewVerifier(): void
    {
        $request = new ZitadelPkceStep(new Secure())->prepare(new ZitadelAuthorizeRequest());

        self::assertSame(43, strlen((string) $request->verifier));
        self::assertSame(
            rtrim(strtr(base64_encode(hash('sha256', (string) $request->verifier, true)), '+/', '-_'), '='),
            $request->parameters['code_challenge'] ?? null,
        );
        self::assertSame('S256', $request->parameters['code_challenge_method'] ?? null);
    }

    public function testMakesTheChallengeOfEveryLibrary(): void
    {
        $run = 0;
        foreach (Vectors::cases('pkce') as [$case]) {
            $verifier = Vectors::text($case['verifier']);
            $bytes = base64_decode(strtr($verifier, '-_', '+/'), true);
            // The step writes its random bytes as the verifier, so only such a verifier can be given.
            if ($bytes === false || strlen($bytes) !== 32 || rtrim(strtr(base64_encode($bytes), '+/', '-_'), '=') !== $verifier) {
                self::assertSame($case['challenge'], rtrim(strtr(base64_encode(hash('sha256', $verifier, true)), '+/', '-_'), '='));
                continue;
            }
            $engine = new class ($bytes) implements CryptoSafeEngine {
                private int $offset = 0;

                public function __construct(private readonly string $bytes) {}

                #[\Override]
                public function generate(): string
                {
                    $part = substr($this->bytes, $this->offset, 8);
                    $this->offset += 8;

                    return $part;
                }
            };
            $request = new ZitadelPkceStep($engine)->prepare(new ZitadelAuthorizeRequest());
            $run++;

            self::assertSame($verifier, $request->verifier);
            self::assertSame($case['challenge'], $request->parameters['code_challenge'] ?? null);
        }

        self::assertGreaterThan(0, $run);
    }
}
