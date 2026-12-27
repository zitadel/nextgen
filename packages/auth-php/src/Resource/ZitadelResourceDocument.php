<?php

declare(strict_types=1);

namespace Zitadel\Auth\Resource;

use Psr\Http\Message\ResponseFactoryInterface;
use Psr\Http\Message\ResponseInterface;
use Psr\Http\Message\StreamFactoryInterface;
use Zitadel\Auth\Identifier\ZitadelIssuer;
use Zitadel\Auth\Identifier\ZitadelResourceUrl;
use Zitadel\Auth\Identifier\ZitadelScope;
use Zitadel\Auth\Internal\Json;

/**
 * The protected resource metadata (RFC 9728).
 */
final readonly class ZitadelResourceDocument implements \JsonSerializable
{
    /**
     * @param list<ZitadelScope> $scopes
     * @param list<string> $dpopAlgorithms the accepted algorithms of DPoP proofs, empty without DPoP
     * @param bool $dpopRequired a token is accepted only with a DPoP proof
     */
    public function __construct(
        public ZitadelResourceUrl $resource,
        public ZitadelIssuer $issuer,
        public array $scopes = [],
        public array $dpopAlgorithms = [],
        public bool $dpopRequired = false,
    ) {}

    /** @return array<string, mixed> */
    #[\Override]
    public function jsonSerialize(): array
    {
        $document = [
            'resource' => $this->resource->value,
            'authorization_servers' => [$this->issuer->value],
            'bearer_methods_supported' => ['header'],
        ];
        if ($this->scopes !== []) {
            $document['scopes_supported'] = array_map(static fn(ZitadelScope $s): string => $s->value, $this->scopes);
        }

        if ($this->dpopAlgorithms !== []) {
            $document['dpop_signing_alg_values_supported'] = $this->dpopAlgorithms;
            if ($this->dpopRequired) {
                $document['dpop_bound_access_tokens_required'] = true;
            }
        }

        return $document;
    }

    #[\NoDiscard]
    public function toResponse(ResponseFactoryInterface $responses, StreamFactoryInterface $streams): ResponseInterface
    {
        return $responses->createResponse(200)
            ->withHeader('Content-Type', 'application/json')
            ->withHeader('Access-Control-Allow-Origin', '*')
            ->withBody($streams->createStream(Json::encode($this->jsonSerialize())));
    }
}
