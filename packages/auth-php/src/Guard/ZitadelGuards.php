<?php

declare(strict_types=1);

namespace Zitadel\Auth\Guard;

use Psr\Clock\ClockInterface;
use Zitadel\Auth\Authorize\ZitadelAssurance;
use Zitadel\Auth\Dialect\ZitadelDialectInterface;
use Zitadel\Auth\Dialect\ZitadelExpectation;
use Zitadel\Auth\Dialect\ZitadelPrincipalKind;
use Zitadel\Auth\Dialect\ZitadelTokenVerifierInterface;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Identifier\ZitadelRole;
use Zitadel\Auth\Identifier\ZitadelScope;
use Zitadel\Auth\Identifier\ZitadelTeamId;
use Zitadel\Auth\Internal\RefuseAll;
use Zitadel\Auth\Permission\ZitadelAction;
use Zitadel\Auth\Permission\ZitadelDeciderInterface;
use Zitadel\Auth\Permission\ZitadelRoleDecider;
use Zitadel\Auth\Permission\ZitadelScopeDecider;
use Zitadel\Auth\Port\ZitadelHttp;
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
        private ?ZitadelHttp $http = null,
        private int $leeway = 60,
    ) {}

    public function login(string $loginPath = '/auth/login'): ZitadelLoginGuard
    {
        return new ZitadelLoginGuard(
            $this->sessions ?? throw new ZitadelConfigInvalidException('redirectUrl', 'is required for web login'),
            $this->dialect,
            $loginPath,
        );
    }

    public function role(ZitadelRole $role, ?ZitadelTeamId $team = null): ZitadelPermissionGuard
    {
        return new ZitadelPermissionGuard(new ZitadelRoleDecider(), $role, $team);
    }

    public function scope(ZitadelScope $scope): ZitadelPermissionGuard
    {
        return new ZitadelPermissionGuard(new ZitadelScopeDecider(), $scope);
    }

    /** Needs the `decider` option; without one the action is refused. */
    public function can(ZitadelAction $action): ZitadelGuardInterface
    {
        return $this->decider === null ? new RefuseAll() : new ZitadelPermissionGuard($this->decider, $action);
    }

    public function stepUp(ZitadelAssurance $assurance): ZitadelAssuranceGuard
    {
        return new ZitadelAssuranceGuard($assurance, $this->clock, $this->mfaAcrValues, $this->leeway);
    }

    /**
     * For an API: a session or, for services, an access token. No login starts.
     *
     * @param list<ZitadelPrincipalKind> $callers
     */
    public function reject(
        array $callers = [ZitadelPrincipalKind::User],
        ?ZitadelExpectation $expectation = null,
    ): ZitadelGuardInterface {
        return $this->verifier === null ? new RefuseAll() : new ZitadelRejectGuard(
            $this->verifier,
            $callers,
            $expectation,
            $this->sessions,
            $this->dialect,
        );
    }

    /** Any guard as PSR-15 middleware. */
    public function middleware(ZitadelGuardInterface $guard): ZitadelGuardMiddleware
    {
        return new ZitadelGuardMiddleware($guard, $this->http ?? throw new ZitadelConfigInvalidException('http', 'is required'));
    }

    public function noActor(): ZitadelActorGuard
    {
        return new ZitadelActorGuard();
    }

    public function all(ZitadelGuardInterface ...$guards): ZitadelAllGuards
    {
        return new ZitadelAllGuards(...$guards);
    }
}
