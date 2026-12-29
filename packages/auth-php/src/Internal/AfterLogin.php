<?php

declare(strict_types=1);

namespace Zitadel\Auth\Internal;

use Psr\Http\Message\ServerRequestInterface;
use Zitadel\Auth\Dialect\ZitadelPrincipal;
use Zitadel\Auth\Guard\ZitadelAllGuards;
use Zitadel\Auth\Guard\ZitadelGuardInterface;
use Zitadel\Auth\Guard\ZitadelProceed;
use Zitadel\Auth\Guard\ZitadelRefuse;
use Zitadel\Auth\Login\ZitadelRedirect;
use Zitadel\Auth\Session\ZitadelSessions;
use Zitadel\Auth\Session\ZitadelUserSession;

/**
 * A guard that only checks the caller, behind the login guard that finds one. A caller that an
 * earlier guard found without a session, such as one of a token, is checked as it is.
 *
 * @internal
 */
final readonly class AfterLogin implements ZitadelGuardInterface
{
    public function __construct(
        private ZitadelGuardInterface $login,
        public ZitadelGuardInterface $guard,
        private ?ZitadelSessions $sessions = null,
    ) {}

    #[\Override]
    public function decide(ServerRequestInterface $request): ZitadelProceed|ZitadelRedirect|ZitadelRefuse
    {
        $principal = $request->getAttribute(ZitadelPrincipal::class);

        return $principal instanceof ZitadelPrincipal
            && !Caller::foreign($principal, $this->sessions)
            && !$request->getAttribute(ZitadelUserSession::class) instanceof ZitadelUserSession
                ? $this->guard->decide($request)
                : new ZitadelAllGuards($this->login, $this->guard)->decide($request);
    }
}
