<?php

declare(strict_types=1);

namespace Zitadel\Auth\Laravel\Mcp;

use Mcp\Server\Capability\RegistryInterface;
use Zitadel\Auth\AuthZen\ZitadelCelSubset;
use Zitadel\Auth\AuthZen\ZitadelExpressionEvaluatorInterface;
use Zitadel\Auth\Dialect\ZitadelPrincipalKind;
use Zitadel\Auth\Dialect\ZitadelTokenVerifierInterface;
use Zitadel\Auth\Identifier\ZitadelAudience;
use Zitadel\Auth\Identifier\ZitadelResourceUrl;
use Zitadel\Auth\Mcp\ZitadelCoazEvaluatorInterface;
use Zitadel\Auth\Mcp\ZitadelMcpGate;
use Zitadel\Auth\Proof\ZitadelProofCheckerInterface;
use Zitadel\Auth\ZitadelAuth;

/**
 * Builds the gate in front of an MCP server of this application. The gate is a PSR-15 middleware
 * for the transport of `mcp/sdk`; `ZitadelRequestAdapter` converts the request and the response.
 *
 * @internal
 */
final readonly class ZitadelMcpGateFactory
{
    /** @param list<string> $origins the origins of `zitadel.mcp.origins` */
    public function __construct(private ZitadelAuth $auth, private array $origins = [], private bool $visibleToEveryone = false) {}

    /**
     * @param list<ZitadelAudience> $audiences further accepted audiences; ZITADEL v4 needs the project ID
     * @param list<ZitadelPrincipalKind> $callers
     * @param list<string> $hosts the served `Host` values; the host of the address by default
     * @param list<string> $origins further `Origin` values of browser clients, besides the
     *                              configured ones; the origin of the address is always accepted
     * @param list<ZitadelProofCheckerInterface> $proofs proofs that a token must come with
     */
    public function create(
        RegistryInterface $registry,
        ZitadelResourceUrl|string $url,
        array $audiences = [],
        ?ZitadelTokenVerifierInterface $verifier = null,
        array $callers = [ZitadelPrincipalKind::User],
        bool $anonymousListing = true,
        ?ZitadelCoazEvaluatorInterface $coaz = null,
        array $hosts = [],
        array $origins = [],
        array $proofs = [],
        int $bodyLimit = 1_048_576,
        ZitadelExpressionEvaluatorInterface $expressions = new ZitadelCelSubset(),
        ?bool $visibleToEveryone = null,
    ): ZitadelMcpGate {
        return new ZitadelMcpGate(
            $this->auth,
            $registry,
            is_string($url) ? new ZitadelResourceUrl($url) : $url,
            $audiences,
            $verifier,
            $callers,
            $anonymousListing,
            $this->auth->options->mfaAcrValues,
            hosts: $hosts,
            coaz: $coaz,
            origins: [...$this->origins, ...$origins],
            proofs: $proofs,
            bodyLimit: $bodyLimit,
            expressions: $expressions,
            visibleToEveryone: $visibleToEveryone ?? $this->visibleToEveryone,
        );
    }
}
