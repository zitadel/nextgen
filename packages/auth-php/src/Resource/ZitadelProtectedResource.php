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
use Zitadel\Auth\Failure\ZitadelChallenge;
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
use Zitadel\Auth\Proof\ZitadelProofCheckerInterface;

/**
 * One API: its address is the audience of its tokens, and it guards its routes.
 */
final readonly class ZitadelProtectedResource implements ZitadelGuardInterface
{
    public string $metadataUrl;

    /**
     * @param list<ZitadelScope> $scopes every one of them is needed
     * @param list<ZitadelRole> $roles one of them is needed, when the list is not empty
     * @param non-empty-list<ZitadelPrincipalKind> $callers who may call
     * @param ZitadelTokenVerifierInterface|null $opaque checks a token that is not a JWT
     * @param list<ZitadelAudience> $audiences further accepted audiences, besides the address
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
        private string $tokenType = 'at+jwt',
        private array $proofs = [],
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
        return new ZitadelResourceDocument($this->url, $this->issuer, $this->scopes);
    }

    public function expectation(): ZitadelExpectation
    {
        return new ZitadelExpectation(
            $this->issuer,
            [ZitadelAudience::fromResourceUrl($this->url), ...$this->audiences],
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
        $headers = $request->getHeader('Authorization');
        // A token in the query, or two headers, is ambiguous (RFC 6750).
        if (array_key_exists('access_token', $request->getQueryParams()) || count($headers) > 1) {
            return $this->refuse(400, ZitadelErrorCode::TokenInvalid, 'invalid_request');
        }
        if (preg_match('/^Bearer(?: +(.*))?$/iD', $headers[0] ?? '', $match) !== 1) {
            return $this->refuse(401, ZitadelErrorCode::LoginRequired);
        }
        $value = trim($match[1] ?? '');
        if ($value === '' || preg_match('/[\s,]/', $value) === 1) {
            return $this->refuse(400, ZitadelErrorCode::TokenInvalid, 'invalid_request');
        }
        try {
            $principal = $this->verify(new ZitadelAccessToken($value));
        } catch (ZitadelTemporaryException|ZitadelServerRefusedException $e) {
            return new ZitadelRefuse(503, $e->errorCode, headers: ['Retry-After' => '5'], previous: $e);
        } catch (ZitadelAuthException $e) {
            return $this->refuse(401, $e->errorCode, 'invalid_token', $e);
        }
        // A token that is bound to a key is worthless without a check of that key.
        if (
            $principal->claims->get('cnf') !== null
            && !array_any($this->proofs, static fn(ZitadelProofCheckerInterface $p): bool => $p->bindsKey())
        ) {
            return $this->refuse(401, ZitadelErrorCode::ProofInvalid, 'invalid_token');
        }
        try {
            foreach ($this->proofs as $proof) {
                $proof->check($request, $principal->claims);
            }
        } catch (ZitadelTemporaryException $e) {
            return new ZitadelRefuse(503, $e->errorCode, headers: ['Retry-After' => '5'], previous: $e);
        } catch (ZitadelAuthException $e) {
            return $this->refuse(401, $e->errorCode, 'invalid_token', $e);
        }
        if (!in_array($principal->kind, $this->callers, true)) {
            return $this->refuse(403, ZitadelErrorCode::PermissionMissing);
        }
        if (array_any($this->scopes, static fn(ZitadelScope $s): bool => !$principal->hasScope($s))) {
            return $this->refuse(403, ZitadelErrorCode::PermissionMissing, 'insufficient_scope');
        }
        $team = $principal->team;
        if ($this->roles !== [] && ($team === null || !array_any($this->roles, static fn(ZitadelRole $r): bool => $principal->hasRole($r, $team)))) {
            return $this->refuse(403, ZitadelErrorCode::PermissionMissing);
        }

        return new ZitadelProceed($principal);
    }

    private function refuse(
        int $status,
        ZitadelErrorCode $code,
        ?string $error = null,
        ?\Throwable $previous = null,
    ): ZitadelRefuse {
        $parameters = $error === null ? [] : ['error' => $error];
        if ($this->scopes !== [] && ($status === 401 || $error === 'insufficient_scope')) {
            $parameters['scope'] = implode(' ', array_map(static fn(ZitadelScope $s): string => $s->value, $this->scopes));
        }
        $parameters['resource_metadata'] = $this->metadataUrl;
        $problem = $this->problemDetails ? new ZitadelProblem('about:blank', $code->value, $status) : null;

        return new ZitadelRefuse($status, $code, new ZitadelChallenge('Bearer', $parameters), $problem, previous: $previous);
    }
}
