<?php

declare(strict_types=1);

namespace Zitadel\Auth\Symfony\Mcp;

use Mcp\Server\Capability\RegistryInterface;
use Zitadel\Auth\Authzen\ZitadelCelSubset;
use Zitadel\Auth\Authzen\ZitadelCoazEvaluatorInterface;
use Zitadel\Auth\Authzen\ZitadelExpressionEvaluatorInterface;
use Zitadel\Auth\Dialect\ZitadelPrincipalKind;
use Zitadel\Auth\Dialect\ZitadelTokenVerifierInterface;
use Zitadel\Auth\Identifier\ZitadelAudience;
use Zitadel\Auth\Identifier\ZitadelResourceUrl;
use Zitadel\Auth\Policy\ZitadelMcpEndpoint;
use Zitadel\Auth\Proof\ZitadelProofCheckerInterface;
use Zitadel\Auth\ZitadelAuth;

/**
 * Builds the endpoint in front of an MCP server of this application. The endpoint is a PSR-15 middleware
 * for the transport of `mcp/sdk`; `ZitadelRequestAdapter` converts the request and the response.
 *
 * @internal
 */
final readonly class ZitadelMcpEndpointFactory
{
    /** @param list<string> $origins the origins of `zitadel.mcp.origins` */
    public function __construct(private ZitadelAuth $auth, private array $origins = [], private bool $visibleToEveryone = false) {}

    /**
     * @param list<ZitadelAudience> $audiences accepted audiences, instead of the address; ZITADEL v4 needs the project ID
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
        ?ZitadelCoazEvaluatorInterface $decider = null,
        ?string $authzen = null,
        array $hosts = [],
        array $origins = [],
        array $proofs = [],
        int $bodyLimit = 1_048_576,
        ZitadelExpressionEvaluatorInterface $expressions = new ZitadelCelSubset(),
        ?bool $visibleToEveryone = null,
    ): ZitadelMcpEndpoint {
        return new ZitadelMcpEndpoint(
            $this->auth,
            $registry,
            is_string($url) ? new ZitadelResourceUrl($url) : $url,
            $audiences,
            $verifier,
            $callers,
            $anonymousListing,
            $this->auth->options->mfaAcrValues,
            hosts: $hosts,
            decider: $decider,
            authzen: $authzen,
            origins: [...$this->origins, ...$origins],
            proofs: $proofs,
            bodyLimit: $bodyLimit,
            expressions: $expressions,
            visibleToEveryone: $visibleToEveryone ?? $this->visibleToEveryone,
        );
    }
}
