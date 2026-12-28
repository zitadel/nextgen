<?php

declare(strict_types=1);

namespace Zitadel\Auth\Guard;

use Psr\Http\Message\ServerRequestInterface;
use Zitadel\Auth\Credential\ZitadelAccessToken;
use Zitadel\Auth\Dialect\ZitadelDialectInterface;
use Zitadel\Auth\Dialect\ZitadelExpectation;
use Zitadel\Auth\Dialect\ZitadelPrincipal;
use Zitadel\Auth\Dialect\ZitadelPrincipalKind;
use Zitadel\Auth\Dialect\ZitadelTokenVerifierInterface;
use Zitadel\Auth\Dialect\ZitadelV4Dialect;
use Zitadel\Auth\Failure\ZitadelAuthException;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Failure\ZitadelErrorCode;
use Zitadel\Auth\Failure\ZitadelTemporaryException;
use Zitadel\Auth\Identifier\ZitadelResourceUrl;
use Zitadel\Auth\Internal\Binding;
use Zitadel\Auth\Internal\Caller;
use Zitadel\Auth\Internal\CrossSite;
use Zitadel\Auth\Internal\SessionOwner;
use Zitadel\Auth\Proof\ZitadelProofCheckerInterface;
use Zitadel\Auth\Session\ZitadelCookie;
use Zitadel\Auth\Session\ZitadelSessions;
use Zitadel\Auth\Session\ZitadelUserSession;

/**
 * For an API: a request with a session passes, and without one it gets 401. No login starts.
 * With `service` in `callers`, the access token of the request is checked too.
 */
final readonly class ZitadelRejectGuard implements ZitadelGuardInterface
{
    /**
     * @param list<ZitadelPrincipalKind> $callers
     * @param ZitadelExpectation|null $expectation what an access token must hold; needed for services
     * @param ZitadelSessions|null $sessions loads the session when no middleware did; null for a
     *                                       guard that takes tokens only
     * @param ZitadelResourceUrl|null $address the public address of the API; needed for proofs
     * @param list<ZitadelProofCheckerInterface> $proofs checkers of the proofs of a token
     */
    public function __construct(
        private ZitadelTokenVerifierInterface $verifier,
        private array $callers = [ZitadelPrincipalKind::User],
        private ?ZitadelExpectation $expectation = null,
        private ?ZitadelSessions $sessions = null,
        private ZitadelDialectInterface $dialect = new ZitadelV4Dialect(),
        private ?ZitadelResourceUrl $address = null,
        private array $proofs = [],
    ) {
        if ($callers === [] || (in_array(ZitadelPrincipalKind::Service, $callers, true) && $expectation === null)) {
            throw new ZitadelConfigInvalidException('callers', 'needs an expectation for services');
        }
        if (
            ($address !== null || $proofs !== [])
            && ($address === null || $expectation === null || $proofs === [])
        ) {
            throw new ZitadelConfigInvalidException('proofs', 'needs an address, an expectation and at least one checker');
        }
    }

    #[\Override]
    public function decide(ServerRequestInterface $request): ZitadelProceed|ZitadelRefuse
    {
        $cookies = [];
        try {
            if ($this->expectation !== null) {
                $result = $this->token($request, $this->expectation);
                if ($result !== null) {
                    return $result;
                }
            }
            if ($this->sessions !== null) {
                $session = SessionOwner::held($request, $this->sessions);
                if (!$session instanceof ZitadelUserSession) {
                    [$session, $cookies] = $this->sessions->fresh($request);
                }
                if ($session instanceof ZitadelUserSession) {
                    $session->accessToken();
                    $principal = $session->principal($this->dialect);

                    return CrossSite::refusal($request, $cookies, $this->sessions->host($request)) ?? $this->pass($principal, $session, $cookies);
                }
            }
        } catch (ZitadelTemporaryException $e) {
            return new ZitadelRefuse(503, $e->errorCode, headers: ['Retry-After' => '5'], previous: $e);
        } catch (ZitadelAuthException $e) {
            return $this->refuse(401, $e->errorCode, previous: $e);
        }

        return $this->refuse(401, ZitadelErrorCode::LoginRequired, cookies: $cookies);
    }

    /** The answer for a request with a token, or null when it has none. */
    private function token(ServerRequestInterface $request, ZitadelExpectation $expectation): ZitadelProceed|ZitadelRefuse|null
    {
        ['scheme' => $scheme, 'token' => $value, 'invalid' => $invalid] = Binding::token($request);
        if ($invalid) {
            return $this->refuse(400, ZitadelErrorCode::TokenInvalid, 'invalid_request', scheme: $scheme);
        }
        if ($scheme === null) {
            return null;
        }
        try {
            $principal = $this->verifier->verify(new ZitadelAccessToken($value), $expectation);
        } catch (ZitadelTemporaryException $e) {
            return new ZitadelRefuse(503, $e->errorCode, headers: ['Retry-After' => '5'], previous: $e);
        } catch (ZitadelAuthException $e) {
            return $this->refuse(401, $e->errorCode, 'invalid_token', $e, scheme: $scheme);
        }
        $public = $this->address === null ? $request : Binding::public($request, $this->address);
        [$headers, $refused] = Binding::check($public, $scheme, $principal->claims, $this->proofs);
        if ($refused !== null) {
            return $refused->status !== 401
                ? new ZitadelRefuse($refused->status, $refused->code, headers: $headers + ['Retry-After' => '5'], previous: $refused->cause)
                : $this->refuse($refused->status, $refused->code, $refused->name, $refused->cause, scheme: $scheme, headers: $headers);
        }

        return $this->pass($principal, headers: $headers);
    }

    /**
     * @param list<ZitadelCookie> $cookies
     * @param array<string, string> $headers
     */
    private function pass(
        ZitadelPrincipal $principal,
        ?ZitadelUserSession $session = null,
        array $cookies = [],
        array $headers = [],
    ): ZitadelProceed|ZitadelRefuse {
        Caller::own($principal, $this->sessions);

        return in_array($principal->kind, $this->callers, true)
            ? new ZitadelProceed($principal, $session, $cookies, $headers)
            : new ZitadelRefuse(403, ZitadelErrorCode::PermissionMissing, headers: $headers, cookies: $cookies);
    }

    /**
     * A refusal has an empty body.
     *
     * @param list<ZitadelCookie> $cookies
     * @param array<string, string> $headers
     */
    private function refuse(
        int $status,
        ZitadelErrorCode $code,
        ?string $error = null,
        ?\Throwable $previous = null,
        array $cookies = [],
        ?string $scheme = null,
        array $headers = [],
    ): ZitadelRefuse {
        $challenges = Binding::challenges($error === null ? [] : ['error' => $error], $scheme, $this->proofs);

        return new ZitadelRefuse($status, $code, $challenges[0], headers: $headers, previous: $previous, cookies: $cookies, alternatives: array_slice($challenges, 1));
    }
}
