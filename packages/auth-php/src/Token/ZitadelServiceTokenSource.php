<?php

declare(strict_types=1);

namespace Zitadel\Auth\Token;

use Psr\Clock\ClockInterface;
use Zitadel\Auth\Credential\ZitadelAccessToken;
use Zitadel\Auth\Credential\ZitadelSealer;
use Zitadel\Auth\Credential\ZitadelSecret;
use Zitadel\Auth\Failure\ZitadelTokenInvalidException;
use Zitadel\Auth\Grant\ZitadelGrantInterface;
use Zitadel\Auth\Grant\ZitadelTokenClient;
use Zitadel\Auth\Identifier\ZitadelResourceUrl;
use Zitadel\Auth\Identifier\ZitadelScope;
use Zitadel\Auth\Internal\Base64Url;
use Zitadel\Auth\Internal\Json;
use Zitadel\Auth\Internal\ProofSource;
use Zitadel\Auth\Internal\Revocations;
use Zitadel\Auth\Internal\Telemetry;
use Zitadel\Auth\Port\ZitadelCacheInterface;
use Zitadel\Auth\Port\ZitadelServices;
use Zitadel\Auth\Proof\ZitadelDPoPSender;
use Zitadel\Auth\Proof\ZitadelProofSenderInterface;

/**
 * A token for a job without a user. It is reused until 30 seconds before it expires, and one
 * without a lifetime for 30 seconds, without the cache.
 *
 * With `secrets` it is kept sealed in the cache, so that all processes share it. Without them it
 * stays in the memory of this process only.
 */
final class ZitadelServiceTokenSource implements ZitadelTokenSourceInterface, ProofSource
{
    private ?ZitadelAccessToken $token = null;

    private int $expires = 0;

    public function __construct(
        private readonly ZitadelTokenClient $client,
        private readonly ZitadelGrantInterface $grant,
        private readonly ClockInterface $clock,
        private readonly ?ZitadelCacheInterface $cache = null,
        private readonly ?ZitadelSealer $sealer = null,
        private readonly string $key = '',
        private readonly ?ZitadelProofSenderInterface $proof = null,
    ) {}

    /**
     * @param list<ZitadelSecret> $secrets
     * @param string $owner names the client of the token
     * @param list<ZitadelScope> $scopes the scopes of the grant
     *
     * @internal
     */
    public static function cached(
        ZitadelTokenClient $client,
        ZitadelGrantInterface $grant,
        ZitadelServices $services,
        array $secrets,
        string $owner,
        array $scopes = [],
        ?ZitadelResourceUrl $resource = null,
        ?ZitadelProofSenderInterface $proof = null,
    ): self {
        $sealer = $secrets === [] ? null : new ZitadelSealer($secrets);
        // A bound token is of use only with its key.
        if ($proof instanceof ZitadelDPoPSender) {
            $owner .= "\0dpop:" . $proof->thumbprint;
        }
        $named = implode(' ', array_map(static fn(ZitadelScope $scope): string => $scope->value, $scopes));
        $key = 'zitadel:token:' . Base64Url::encode(hash('sha256', $owner . "\0" . ($resource->value ?? '') . "\0" . $named, true));

        return new self($client, $grant, $services->clock, $sealer === null ? null : $services->cache, $sealer, $key, $proof);
    }

    /** @internal */
    #[\Override]
    public function proofSender(): ?ZitadelProofSenderInterface
    {
        return $this->proof;
    }

    #[\Override]
    public function token(): ZitadelAccessToken
    {
        $soon = $this->clock->now()->getTimestamp() + 30;
        $revocations = Revocations::of($this->clock);
        if ($this->token !== null && $this->expires > $soon && !$revocations->has($this->token->reveal())) {
            return $this->token;
        }
        $held = $this->read();
        if ($held !== null && $held[1] > $soon && !$revocations->has($held[0]->reveal())) {
            [$this->token, $this->expires] = $held;

            return $this->token;
        }
        $set = $this->client->send($this->grant);
        $this->token = $set->accessToken;
        $this->expires = $set->expiresAt ?? $soon + 30;
        if ($this->cache !== null && $this->sealer !== null && $set->expiresAt !== null && $this->expires > $soon) {
            $value = Json::encode(['Token' => $this->token->reveal(), 'Expires' => gmdate('Y-m-d\TH:i:s\Z', $this->expires)]);
            $this->cache->put($this->key, $this->sealer->seal(Revocations::PURPOSE, $value), $this->expires - $soon);
            if ($revocations->has($this->token->reveal())) {
                Revocations::forget($this->cache, $this->sealer, $this->key, $this->token->reveal());
            }
        }

        return $this->token;
    }

    /** @return array{ZitadelAccessToken, int}|null */
    private function read(): ?array
    {
        if ($this->cache === null || $this->sealer === null) {
            return null;
        }
        Revocations::of($this->clock)->watch($this->cache, $this->sealer, $this->key);
        $value = $this->cache->get($this->key);
        Telemetry::lookup('token', $value !== null);
        if ($value === null) {
            return null;
        }
        try {
            $data = Json::object($this->sealer->open(Revocations::PURPOSE, $value));
        } catch (ZitadelTokenInvalidException) {
            return null;
        }
        $token = $data['Token'] ?? null;
        $written = $data['Expires'] ?? null;
        $expires = is_string($written) ? strtotime((string) preg_replace('/\.\d+/', '', $written)) : false;

        return is_string($token) && $token !== '' && $expires !== false ? [new ZitadelAccessToken($token), $expires] : null;
    }
}
