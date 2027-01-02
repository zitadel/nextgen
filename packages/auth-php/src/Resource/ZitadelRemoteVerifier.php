<?php

declare(strict_types=1);

namespace Zitadel\Auth\Resource;

use Psr\Clock\ClockInterface;
use Zitadel\Auth\Credential\ZitadelAccessToken;
use Zitadel\Auth\Dialect\ZitadelDialectInterface;
use Zitadel\Auth\Dialect\ZitadelExpectation;
use Zitadel\Auth\Dialect\ZitadelPrincipal;
use Zitadel\Auth\Dialect\ZitadelTokenVerifierInterface;
use Zitadel\Auth\Failure\ZitadelTokenExpiredException;
use Zitadel\Auth\Failure\ZitadelTokenInvalidException;
use Zitadel\Auth\Grant\ZitadelTokenClient;
use Zitadel\Auth\Identifier\ZitadelAudience;
use Zitadel\Auth\Internal\Base64Url;
use Zitadel\Auth\Internal\Json;
use Zitadel\Auth\Internal\Telemetry;
use Zitadel\Auth\Jose\ZitadelClaims;
use Zitadel\Auth\Port\ZitadelCacheInterface;
use Zitadel\Auth\Telemetry\ZitadelAttributes;

/**
 * Asks ZITADEL if a token is valid (RFC 7662).
 */
final readonly class ZitadelRemoteVerifier implements ZitadelTokenVerifierInterface
{
    /**
     * @param int $cacheForSeconds how long an answer is reused; 0 asks every time, so a revoked
     *                             token is refused at once
     */
    public function __construct(
        private ZitadelTokenClient $client,
        private ZitadelDialectInterface $dialect,
        private ZitadelCacheInterface $cache,
        private ClockInterface $clock,
        private int $cacheForSeconds = 0,
        private int $leeway = 60,
    ) {}

    #[\Override]
    public function verify(#[\SensitiveParameter] ZitadelAccessToken $token, ZitadelExpectation $want): ZitadelPrincipal
    {
        return Telemetry::span(
            ZitadelAttributes::SPAN_TOKEN_INTROSPECT,
            [],
            fn(): ZitadelPrincipal => $this->verifyTraced($token, $want),
        );
    }

    private function verifyTraced(#[\SensitiveParameter] ZitadelAccessToken $token, ZitadelExpectation $want): ZitadelPrincipal
    {
        $claims = new ZitadelClaims($this->introspect($token));
        $now = $this->clock->now()->getTimestamp();
        $invalid = new ZitadelTokenInvalidException('The token is not valid for this API.');
        // A refresh token can be active too, but it gives no permission to call an API.
        if ($claims->get('active') !== true || $claims->get('token_type') === 'refresh_token') {
            throw $invalid;
        }
        // Introspection answers in the form of RFC 7662, which may name no JWT type, so a required type must be named by the answer.
        $type = $claims->get('typ');
        if ($want->tokenType !== null && (!is_string($type) || strcasecmp($type, $want->tokenType) !== 0)) {
            throw $invalid;
        }
        $expiry = $claims->time('exp') ?? throw $invalid;
        if ($expiry + $this->leeway <= $now) {
            throw new ZitadelTokenExpiredException('The token expired.');
        }
        $start = $claims->time('nbf');
        $wanted = array_map(static fn(ZitadelAudience $a): string => $a->value, $want->audiences);
        if (
            ($claims->get('nbf') !== null && ($start === null || $start - $this->leeway > $now))
            || $claims->string('iss') !== $want->issuer->value
            || array_intersect($wanted, $claims->strings('aud')) === []
        ) {
            throw $invalid;
        }

        return $this->dialect->principal($claims)->withToken($token);
    }

    /** @return array<string, mixed> */
    private function introspect(ZitadelAccessToken $token): array
    {
        if ($this->cacheForSeconds < 1) {
            return $this->client->introspect($token->reveal());
        }
        $key = 'zitadel:introspection:' . Base64Url::encode(hash('sha256', $token->reveal(), true));
        $cached = $this->cache->get($key);
        Telemetry::lookup('introspection', $cached !== null);
        $answer = $cached === null ? null : Json::object($cached);
        if ($answer !== null) {
            return $answer;
        }
        $answer = $this->client->introspect($token->reveal());
        if (($answer['active'] ?? false) === true) {
            $expiry = $answer['exp'] ?? null;
            $life = is_int($expiry)
                ? min($this->cacheForSeconds, $expiry - $this->clock->now()->getTimestamp())
                : $this->cacheForSeconds;
            if ($life > 0) {
                $this->cache->put($key, Json::encode($answer), $life);
            }
        }

        return $answer;
    }
}
