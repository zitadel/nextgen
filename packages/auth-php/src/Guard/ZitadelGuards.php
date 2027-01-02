<?php

declare(strict_types=1);

namespace Zitadel\Auth\Guard;

use Psr\Clock\ClockInterface;
use Zitadel\Auth\Authorize\ZitadelAssurance;
use Zitadel\Auth\Config\ZitadelSignInOptions;
use Zitadel\Auth\Dialect\ZitadelDialectInterface;
use Zitadel\Auth\Dialect\ZitadelExpectation;
use Zitadel\Auth\Dialect\ZitadelPrincipalKind;
use Zitadel\Auth\Dialect\ZitadelTokenVerifierInterface;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Identifier\ZitadelResourceUrl;
use Zitadel\Auth\Identifier\ZitadelRole;
use Zitadel\Auth\Identifier\ZitadelScope;
use Zitadel\Auth\Identifier\ZitadelTeamId;
use Zitadel\Auth\Identifier\ZitadelUserId;
use Zitadel\Auth\Internal\AfterLogin;
use Zitadel\Auth\Internal\RefuseAll;
use Zitadel\Auth\Login\ZitadelLogin;
use Zitadel\Auth\Permission\ZitadelAction;
use Zitadel\Auth\Permission\ZitadelDeciderInterface;
use Zitadel\Auth\Permission\ZitadelObjectRef;
use Zitadel\Auth\Permission\ZitadelRoleDecider;
use Zitadel\Auth\Permission\ZitadelScopeDecider;
use Zitadel\Auth\Port\ZitadelHttpClient;
use Zitadel\Auth\Proof\ZitadelProofCheckerInterface;
use Zitadel\Auth\Session\ZitadelSessions;

/**
 * Builds the guards from the shared parts.
 */
final readonly class ZitadelGuards
{
    /** @param list<string> $mfaAcrValues */
    public function __construct(
        private ?ZitadelSessions $sessions,
        private ZitadelDialectInterface $dialect,
        private ClockInterface $clock,
        private ?ZitadelDeciderInterface $decider = null,
        private array $mfaAcrValues = ['mfa'],
        private ?ZitadelTokenVerifierInterface $verifier = null,
        private ?ZitadelHttpClient $http = null,
        private int $leeway = 60,
        private ?ZitadelLogin $webLogin = null,
        private ?string $loginPath = null,
        private ?ZitadelSignInOptions $signIn = null,
    ) {}

    /**
     * @param string|null $loginPath the login page; by default `/auth/login`, and in the hosted mode
     *                               the `loginPath` of the configuration
     * @param ZitadelSignInOptions|null $signIn goes on the login page of the hosted mode
     */
    public function login(?string $loginPath = null, ?ZitadelSignInOptions $signIn = null): ZitadelLoginGuard
    {
        return new ZitadelLoginGuard(
            $this->sessions ?? throw new ZitadelConfigInvalidException('redirectUrl', 'is required for web login'),
            $this->dialect,
            $loginPath ?? $this->loginPath ?? '/auth/login',
            $signIn ?? $this->signIn,
        );
    }

    /**
     * For a page of signed-out users, such as the login page: a signed-in user goes to `redirectTo`.
     */
    public function signedOut(string $redirectTo = '/'): ZitadelSignedOutGuard
    {
        return new ZitadelSignedOutGuard(
            $this->sessions ?? throw new ZitadelConfigInvalidException('sessionSource', 'is required'),
            $this->dialect,
            $redirectTo,
        );
    }

    public function role(ZitadelRole $role, ?ZitadelTeamId $team = null): ZitadelGuardInterface
    {
        return $this->afterLogin(new ZitadelPermissionGuard(new ZitadelRoleDecider(), $role, $team, sessions: $this->sessions));
    }

    public function scope(ZitadelScope $scope): ZitadelGuardInterface
    {
        return $this->afterLogin(new ZitadelPermissionGuard(new ZitadelScopeDecider(), $scope, sessions: $this->sessions));
    }

    /** @throws ZitadelConfigInvalidException without the `decider` option */
    public function can(ZitadelAction $action, ?ZitadelObjectRef $object = null): ZitadelGuardInterface
    {
        return $this->afterLogin(new ZitadelPermissionGuard(
            $this->decider ?? throw new ZitadelConfigInvalidException('decider', 'is required for an action'),
            $action,
            object: $object,
            sessions: $this->sessions,
        ));
    }

    public function stepUp(ZitadelAssurance $assurance): ZitadelGuardInterface
    {
        return $this->afterLogin(new ZitadelAssuranceGuard($assurance, $this->clock, $this->mfaAcrValues, $this->leeway, $this->webLogin, $this->sessions));
    }

    /**
     * For an API: a session or, for services, an access token. No login starts.
     *
     * @param list<ZitadelPrincipalKind> $callers
     * @param ZitadelResourceUrl|null $address the public address of the API, for proofs
     * @param list<ZitadelProofCheckerInterface> $proofs checkers of the proofs of a token
     */
    public function reject(
        array $callers = [ZitadelPrincipalKind::User],
        ?ZitadelExpectation $expectation = null,
        ?ZitadelResourceUrl $address = null,
        array $proofs = [],
    ): ZitadelGuardInterface {
        if ($this->verifier === null) {
            // Without a verifier no token is checked, so nothing may ask for it.
            $unused = match (true) {
                $expectation !== null => 'expectation',
                $address !== null || $proofs !== [] => 'proofs',
                $callers !== [ZitadelPrincipalKind::User] => 'callers',
                default => null,
            };

            return $unused === null
                ? new RefuseAll()
                : throw new ZitadelConfigInvalidException($unused, 'needs a token verifier');
        }

        return new ZitadelRejectGuard(
            $this->verifier,
            $callers,
            $expectation,
            $this->sessions,
            $this->dialect,
            $address,
            $proofs,
        );
    }

    /** Any guard as PSR-15 middleware. */
    public function middleware(ZitadelGuardInterface $guard): ZitadelGuardMiddleware
    {
        return new ZitadelGuardMiddleware($guard, $this->http ?? throw new ZitadelConfigInvalidException('http', 'is required'));
    }

    /**
     * @param (\Closure(ZitadelUserId): bool)|null $allowed which other person may act
     */
    public function noActor(?\Closure $allowed = null): ZitadelGuardInterface
    {
        return $this->afterLogin(new ZitadelActorGuard($allowed, $this->sessions));
    }

    public function all(ZitadelGuardInterface ...$guards): ZitadelAllGuards
    {
        return new ZitadelAllGuards(...$guards);
    }

    /** Without web login no request has a session, so there is no login to check first. */
    private function afterLogin(ZitadelGuardInterface $guard): ZitadelGuardInterface
    {
        return $this->sessions === null ? $guard : new AfterLogin($this->login(), $guard, $this->sessions);
    }
}
