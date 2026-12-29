<?php

declare(strict_types=1);

namespace Zitadel\Auth\Resource;

use Psr\Http\Message\ServerRequestInterface;
use Zitadel\Auth\Credential\ZitadelAccessToken;
use Zitadel\Auth\Dialect\ZitadelExpectation;
use Zitadel\Auth\Dialect\ZitadelPrincipal;
use Zitadel\Auth\Dialect\ZitadelPrincipalKind;
use Zitadel\Auth\Dialect\ZitadelTokenVerifierInterface;
use Zitadel\Auth\Failure\ZitadelAuthException;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Failure\ZitadelErrorCode;
use Zitadel\Auth\Failure\ZitadelProblem;
use Zitadel\Auth\Failure\ZitadelServerRefusedException;
use Zitadel\Auth\Failure\ZitadelTemporaryException;
use Zitadel\Auth\Guard\ZitadelGuardInterface;
use Zitadel\Auth\Guard\ZitadelProceed;
use Zitadel\Auth\Guard\ZitadelRefuse;
use Zitadel\Auth\Identifier\ZitadelAudience;
use Zitadel\Auth\Identifier\ZitadelIssuer;
use Zitadel\Auth\Identifier\ZitadelResourceUrl;
use Zitadel\Auth\Identifier\ZitadelRole;
use Zitadel\Auth\Identifier\ZitadelScope;
use Zitadel\Auth\Internal\Binding;
use Zitadel\Auth\Internal\Caller;
use Zitadel\Auth\Proof\ZitadelProofCheckerInterface;
use Zitadel\Auth\Session\ZitadelSessions;

/**
 * One API: its address is the audience of its tokens, and it guards its routes.
 */
final readonly class ZitadelProtectedResource implements ZitadelGuardInterface
{
    public string $metadataUrl;

    /**
     * @param list<ZitadelScope> $scopes every one of them is needed
     * @param list<ZitadelRole> $roles all of them are needed, in the active team, when the list is not empty
     * @param non-empty-list<ZitadelPrincipalKind> $callers who may call
     * @param ZitadelTokenVerifierInterface|null $opaque checks a token that is not a JWT
     * @param list<ZitadelAudience> $audiences accepted audiences, instead of the address
     * @param list<ZitadelProofCheckerInterface> $proofs
     */
    public function __construct(
        public ZitadelResourceUrl $url,
        private ZitadelIssuer $issuer,
        private ZitadelTokenVerifierInterface $verifier,
        private ?ZitadelTokenVerifierInterface $opaque = null,
        private array $scopes = [],
        private array $roles = [],
        private array $callers = [ZitadelPrincipalKind::User],
        private bool $problemDetails = false,
        private array $audiences = [],
        private ?string $tokenType = null,
        private array $proofs = [],
        private ?ZitadelSessions $owner = null,
    ) {
        $uri = new \Uri\Rfc3986\Uri($url->value);
        if ($uri->getRawQuery() !== null) {
            throw new ZitadelConfigInvalidException('resource', 'must not have a query');
        }
        $this->metadataUrl = $uri
            ->withPath('/.well-known/oauth-protected-resource' . rtrim($uri->getRawPath(), '/'))
            ->toRawString();
    }

    public function guard(): ZitadelGuardInterface
    {
        return $this;
    }

    public function document(): ZitadelResourceDocument
    {
        $checker = Binding::schemeChecker($this->proofs);

        return new ZitadelResourceDocument(
            $this->url,
            $this->issuer,
            $this->scopes,
            $checker?->algorithms() ?? [],
            $checker !== null && !Binding::allowsBearer($this->proofs),
        );
    }

    public function expectation(): ZitadelExpectation
    {
        return new ZitadelExpectation(
            $this->issuer,
            $this->audiences !== [] ? $this->audiences : [ZitadelAudience::fromResourceUrl($this->url)],
            $this->tokenType,
        );
    }

    public function verify(#[\SensitiveParameter] ZitadelAccessToken $token): ZitadelPrincipal
    {
        $verifier = $this->opaque !== null && substr_count($token->reveal(), '.') !== 2 ? $this->opaque : $this->verifier;

        return $verifier->verify($token, $this->expectation());
    }

    #[\Override]
    public function decide(ServerRequestInterface $request): ZitadelProceed|ZitadelRefuse
    {
        ['scheme' => $scheme, 'token' => $value, 'invalid' => $invalid] = Binding::token($request);
        if ($invalid) {
            return $this->refuse($scheme, 400, ZitadelErrorCode::TokenInvalid, 'invalid_request');
        }
        if ($scheme === null) {
            return $this->refuse(null, 401, ZitadelErrorCode::LoginRequired);
        }
        try {
            $principal = $this->verify(new ZitadelAccessToken($value));
        } catch (ZitadelTemporaryException|ZitadelServerRefusedException $e) {
            return new ZitadelRefuse(503, $e->errorCode, headers: ['Retry-After' => '5'], previous: $e);
        } catch (ZitadelAuthException $e) {
            return $this->refuse($scheme, 401, $e->errorCode, 'invalid_token', $e);
        }
        [$headers, $refused] = Binding::check(Binding::public($request, $this->url), $scheme, $principal->claims, $this->proofs);
        if ($refused !== null) {
            return $refused->status !== 401
                ? new ZitadelRefuse($refused->status, $refused->code, headers: $headers + ['Retry-After' => '5'], previous: $refused->cause)
                : $this->refuse($scheme, $refused->status, $refused->code, $refused->name, $refused->cause, $headers);
        }
        if (!in_array($principal->kind, $this->callers, true)) {
            return $this->refuse($scheme, 403, ZitadelErrorCode::PermissionMissing, headers: $headers);
        }
        if (array_any($this->scopes, static fn(ZitadelScope $s): bool => !$principal->hasScope($s))) {
            return $this->refuse($scheme, 403, ZitadelErrorCode::PermissionMissing, 'insufficient_scope', headers: $headers);
        }
        $team = $principal->team;
        if ($this->roles !== [] && ($team === null || !array_all($this->roles, static fn(ZitadelRole $r): bool => $principal->hasRole($r, $team)))) {
            return $this->refuse($scheme, 403, ZitadelErrorCode::PermissionMissing, headers: $headers);
        }

        Caller::own($principal, $this->owner);

        return new ZitadelProceed($principal, headers: $headers);
    }

    /** @param array<string, string> $headers */
    private function refuse(
        ?string $scheme,
        int $status,
        ZitadelErrorCode $code,
        ?string $error = null,
        ?\Throwable $previous = null,
        array $headers = [],
    ): ZitadelRefuse {
        $parameters = $error === null ? [] : ['error' => $error];
        if ($this->scopes !== [] && ($status === 401 || $error === 'insufficient_scope')) {
            $parameters['scope'] = implode(' ', array_map(static fn(ZitadelScope $s): string => $s->value, $this->scopes));
        }
        $parameters['resource_metadata'] = $this->metadataUrl;
        $challenges = Binding::challenges($parameters, $scheme, $this->proofs);
        $problem = $this->problemDetails ? new ZitadelProblem(null, $code->value, $status) : null;

        return new ZitadelRefuse($status, $code, $challenges[0], $problem, $headers, $previous, alternatives: array_slice($challenges, 1));
    }
}
