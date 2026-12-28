<?php

declare(strict_types=1);

namespace Zitadel\Auth\Resource;

use Psr\Clock\ClockInterface;
use Zitadel\Auth\Credential\ZitadelAccessToken;
use Zitadel\Auth\Dialect\ZitadelDialectInterface;
use Zitadel\Auth\Dialect\ZitadelExpectation;
use Zitadel\Auth\Dialect\ZitadelPrincipal;
use Zitadel\Auth\Dialect\ZitadelTokenVerifierInterface;
use Zitadel\Auth\Failure\ZitadelTokenInvalidException;
use Zitadel\Auth\Internal\Telemetry;
use Zitadel\Auth\Jose\ZitadelAlgorithmInterface;
use Zitadel\Auth\Jose\ZitadelJwt;
use Zitadel\Auth\Jose\ZitadelKeySet;
use Zitadel\Auth\Telemetry\ZitadelAttributes;

/**
 * Checks a JWT access token without a call to ZITADEL (RFC 9068). Only the signing keys are loaded.
 */
final readonly class ZitadelLocalVerifier implements ZitadelTokenVerifierInterface
{
    /** @param list<ZitadelAlgorithmInterface> $algorithms */
    public function __construct(
        private ZitadelKeySet $keys,
        private ZitadelDialectInterface $dialect,
        private ClockInterface $clock,
        private array $algorithms,
        private int $leeway = 60,
    ) {}

    #[\Override]
    public function verify(#[\SensitiveParameter] ZitadelAccessToken $token, ZitadelExpectation $want): ZitadelPrincipal
    {
        return Telemetry::span(
            ZitadelAttributes::SPAN_TOKEN_VERIFY,
            [ZitadelAttributes::TOKEN_KIND => 'jwt'],
            fn(): ZitadelPrincipal => $this->verifyTraced($token, $want),
        );
    }

    private function verifyTraced(#[\SensitiveParameter] ZitadelAccessToken $token, ZitadelExpectation $want): ZitadelPrincipal
    {
        $jwt = ZitadelJwt::parse($token->reveal());
        // ZITADEL v4 writes the type `JWT`, so without a required type the claims decide.
        $default = $want->tokenType === null;
        if ($default && !self::isAccessToken($jwt)) {
            throw new ZitadelTokenInvalidException('The token is not an access token.');
        }
        $jwt->accepted($this->algorithms);
        $jwt->verifyAny($this->keys->keys($jwt->keyId(), $jwt->algorithm()), $this->algorithms);
        $jwt->validate(
            $want->issuer,
            $want->audiences,
            $this->clock->now()->getTimestamp(),
            $want->tokenType,
            $this->leeway,
        );

        return $this->dialect->principal($jwt->claims)->withToken($token);
    }

    /** An ID token or a logout token has the type `JWT` too and is told apart by its claims. */
    private static function isAccessToken(ZitadelJwt $jwt): bool
    {
        $type = $jwt->header['typ'] ?? '';
        $type = is_string($type) ? preg_replace('#^application/#', '', strtolower($type)) : null;
        if ($type === 'at+jwt') {
            return true;
        }

        return ($type === 'jwt' || $type === '')
            && array_all(['nonce', 'at_hash', 'sid', 'azp', 'events'], static fn(string $n): bool => !array_key_exists($n, $jwt->claims->all()))
            && is_string($jwt->claims->get('jti'));
    }
}
