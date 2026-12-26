<?php

declare(strict_types=1);

namespace Zitadel\Auth\Guard;

use Psr\Http\Message\ServerRequestInterface;
use Zitadel\Auth\Credential\ZitadelAccessToken;
use Zitadel\Auth\Dialect\ZitadelDialectInterface;
use Zitadel\Auth\Dialect\ZitadelExpectation;
use Zitadel\Auth\Dialect\ZitadelPrincipalKind;
use Zitadel\Auth\Dialect\ZitadelTokenVerifierInterface;
use Zitadel\Auth\Dialect\ZitadelV4Dialect;
use Zitadel\Auth\Failure\ZitadelAuthException;
use Zitadel\Auth\Failure\ZitadelChallenge;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Failure\ZitadelErrorCode;
use Zitadel\Auth\Failure\ZitadelProblem;
use Zitadel\Auth\Failure\ZitadelTemporaryException;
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
        try {
            $session = $request->getAttribute(ZitadelUserSession::class);
            $cookies = [];
            if (!$session instanceof ZitadelUserSession && $this->sessions !== null) {
                [$session, $cookies] = $this->sessions->fresh($request);
            }
            if ($session instanceof ZitadelUserSession && in_array(ZitadelPrincipalKind::User, $this->callers, true)) {
                return new ZitadelProceed($session->principal($this->dialect), $session, $cookies);
            }
            if (
                $this->expectation !== null
                && preg_match('/^Bearer +([^\s,]+)$/iD', $request->getHeaderLine('Authorization'), $match) === 1
            ) {
                $principal = $this->verifier->verify(new ZitadelAccessToken($match[1]), $this->expectation);
                // A bound token needs a proof, which this guard cannot check.
                if ($principal->claims->get('cnf') === null && in_array($principal->kind, $this->callers, true)) {
                    return new ZitadelProceed($principal);
                }
            }
        } catch (ZitadelTemporaryException $e) {
            return new ZitadelRefuse(503, $e->errorCode, headers: ['Retry-After' => '5'], previous: $e);
        } catch (ZitadelAuthException $e) {
            return $this->refuse($e->errorCode, $e);
        }

        return $this->refuse(ZitadelErrorCode::LoginRequired);
    }

    private function refuse(ZitadelErrorCode $code, ?\Throwable $previous = null): ZitadelRefuse
    {
        return new ZitadelRefuse(
            401,
            $code,
            new ZitadelChallenge('Bearer'),
            new ZitadelProblem('about:blank', $code->value, 401),
            previous: $previous,
        );
    }
}
