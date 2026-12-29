<?php

declare(strict_types=1);

namespace Zitadel\Auth\Policy;

use Mcp\Server\Capability\RegistryInterface;
use Mcp\Server\RequestContext;
use Zitadel\Auth\Authzen\ZitadelCelSubset;
use Zitadel\Auth\Authzen\ZitadelCoazEvaluation;
use Zitadel\Auth\Authzen\ZitadelCoazEvaluatorInterface;
use Zitadel\Auth\Authzen\ZitadelCoazResource;
use Zitadel\Auth\Authzen\ZitadelExpressionEvaluatorInterface;
use Zitadel\Auth\Dialect\ZitadelPrincipal;
use Zitadel\Auth\Dialect\ZitadelPrincipalKind;
use Zitadel\Auth\Dialect\ZitadelTokenVerifierInterface;
use Zitadel\Auth\Identifier\ZitadelAudience;
use Zitadel\Auth\Identifier\ZitadelResourceUrl;
use Zitadel\Auth\Identifier\ZitadelScope;
use Zitadel\Auth\Internal\Json;
use Zitadel\Auth\Jose\ZitadelClaims;
use Zitadel\Auth\Proof\ZitadelProofCheckerInterface;
use Zitadel\Auth\ZitadelAuth;

/**
 * The access rules of a tool, prompt or resource. Each helper returns the `_meta` of the entry,
 * which is passed as the `meta` argument of the registration.
 *
 * @return array<string, mixed>
 */
function roles(string ...$roles): array
{
    return create(new ZitadelPolicy(roles: array_values($roles)));
}

/** @return array<string, mixed> */
function scopes(string ...$scopes): array
{
    return create(new ZitadelPolicy(scopes: array_values($scopes)));
}

/**
 * Asks the decider whether the caller may do `$action` on the resource. The `$id` is a literal,
 * or an expression such as the one of `arg()`.
 *
 * @return array<string, mixed>
 */
function coaz(string $action, string $resourceType, string $id): array
{
    return create(new ZitadelPolicy(coaz: [new ZitadelCoazEvaluation($action, new ZitadelCoazResource($resourceType, $id))]));
}

/** The expression of the argument `$name` of the call, for the ID of a resource. */
function arg(string $name): string
{
    return '$params.arguments.' . $name;
}

/**
 * The `_meta` of a policy that is built with the constructor.
 *
 * @return array<string, mixed>
 */
function create(ZitadelPolicy $policy): array
{
    return $policy->meta();
}

/**
 * The raw constructor of the endpoint, as a function. See `ZitadelMcpEndpoint::__construct()`.
 *
 * @param list<ZitadelAudience> $audiences
 * @param list<ZitadelPrincipalKind> $callers
 * @param list<string> $mfaAcrValues
 * @param list<string> $hosts
 * @param list<ZitadelProofCheckerInterface> $proofs
 * @param list<string> $origins
 * @param list<ZitadelScope> $scopes
 */
function mcp(
    ZitadelAuth $auth,
    RegistryInterface $registry,
    ZitadelResourceUrl $resourceUrl,
    array $audiences = [],
    ?ZitadelTokenVerifierInterface $verifier = null,
    array $callers = [ZitadelPrincipalKind::User],
    bool $anonymousListing = true,
    array $mfaAcrValues = ['mfa'],
    int $bodyLimit = 1_048_576,
    array $hosts = [],
    ?ZitadelCoazEvaluatorInterface $decider = null,
    ?string $authzen = null,
    ZitadelExpressionEvaluatorInterface $expressions = new ZitadelCelSubset(),
    array $proofs = [],
    array $origins = [],
    bool $visibleToEveryone = false,
    array $scopes = [],
): ZitadelMcpEndpoint {
    return new ZitadelMcpEndpoint(
        auth: $auth,
        registry: $registry,
        resourceUrl: $resourceUrl,
        audiences: $audiences,
        verifier: $verifier,
        callers: $callers,
        anonymousListing: $anonymousListing,
        mfaAcrValues: $mfaAcrValues,
        bodyLimit: $bodyLimit,
        hosts: $hosts,
        decider: $decider,
        authzen: $authzen,
        expressions: $expressions,
        proofs: $proofs,
        origins: $origins,
        visibleToEveryone: $visibleToEveryone,
        scopes: $scopes,
    );
}

/** The caller of a tool, prompt or resource; null without a token. */
function caller(ZitadelAuth $auth, RequestContext $context): ?ZitadelPrincipal
{
    $token = $context->getAccessToken();

    return $token === null ? null : $auth->options->dialect->principal(
        new ZitadelClaims(Json::map($token->getClaims()) ?? []),
    );
}
