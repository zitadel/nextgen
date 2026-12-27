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
use Zitadel\Auth\Failure\ZitadelChallenge;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Failure\ZitadelErrorCode;
use Zitadel\Auth\Failure\ZitadelTemporaryException;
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
     * @param ZitadelSessions|null $sessions loads the session when no middleware did
     */
    public function __construct(
        private ZitadelTokenVerifierInterface $verifier,
        private array $callers = [ZitadelPrincipalKind::User],
        private ?ZitadelExpectation $expectation = null,
        private ?ZitadelSessions $sessions = null,
        private ZitadelDialectInterface $dialect = new ZitadelV4Dialect(),
    ) {
        if ($callers === [] || (in_array(ZitadelPrincipalKind::Service, $callers, true) && $expectation === null)) {
            throw new ZitadelConfigInvalidException('callers', 'needs an expectation for services');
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
            $session = $request->getAttribute(ZitadelUserSession::class);
            if (!$session instanceof ZitadelUserSession && $this->sessions !== null) {
                [$session, $cookies] = $this->sessions->fresh($request);
            }
            if ($session instanceof ZitadelUserSession) {
                return $this->pass($session->principal($this->dialect), $session, $cookies);
            }
        } catch (ZitadelTemporaryException $e) {
            return new ZitadelRefuse(503, $e->errorCode, headers: ['Retry-After' => '5'], previous: $e);
        } catch (ZitadelAuthException $e) {
            return $this->refuse(401, $e->errorCode, previous: $e);
        }

        return $this->refuse(401, ZitadelErrorCode::LoginRequired, cookies: $cookies);
    }

    /** The answer for a request with a bearer token, or null when it has none. */
    private function token(ServerRequestInterface $request, ZitadelExpectation $expectation): ZitadelProceed|ZitadelRefuse|null
    {
        $headers = $request->getHeader('Authorization');
        // A token in the query, or two headers, is ambiguous (RFC 6750).
        if (array_key_exists('access_token', $request->getQueryParams()) || count($headers) > 1) {
            return $this->refuse(400, ZitadelErrorCode::TokenInvalid, 'invalid_request');
        }
        if (preg_match('/^Bearer(?: +(.*))?$/iD', $headers[0] ?? '', $match) !== 1) {
            return null;
        }
        $value = trim($match[1] ?? '');
        if ($value === '' || preg_match('/[\s,]/', $value) === 1) {
            return $this->refuse(400, ZitadelErrorCode::TokenInvalid, 'invalid_request');
        }
        try {
            $principal = $this->verifier->verify(new ZitadelAccessToken($value), $expectation);
        } catch (ZitadelTemporaryException $e) {
            return new ZitadelRefuse(503, $e->errorCode, headers: ['Retry-After' => '5'], previous: $e);
        } catch (ZitadelAuthException $e) {
            return $this->refuse(401, $e->errorCode, 'invalid_token', $e);
        }
        // A bound token needs a proof, which this guard cannot check.
        if ($principal->claims->get('cnf') !== null) {
            return $this->refuse(401, ZitadelErrorCode::ProofInvalid, 'invalid_token');
        }

        return $this->pass($principal);
    }

    /** @param list<ZitadelCookie> $cookies */
    private function pass(
        ZitadelPrincipal $principal,
        ?ZitadelUserSession $session = null,
        array $cookies = [],
    ): ZitadelProceed|ZitadelRefuse {
        return in_array($principal->kind, $this->callers, true)
            ? new ZitadelProceed($principal, $session, $cookies)
            : new ZitadelRefuse(403, ZitadelErrorCode::PermissionMissing);
    }

    /**
     * A refusal has an empty body.
     *
     * @param list<ZitadelCookie> $cookies
     */
    private function refuse(
        int $status,
        ZitadelErrorCode $code,
        ?string $error = null,
        ?\Throwable $previous = null,
        array $cookies = [],
    ): ZitadelRefuse {
        $challenge = new ZitadelChallenge('Bearer', $error === null ? [] : ['error' => $error]);

        return new ZitadelRefuse($status, $code, $challenge, previous: $previous, cookies: $cookies);
    }
}
