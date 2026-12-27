<?php

declare(strict_types=1);

namespace Zitadel\Auth\Guard;

use Psr\Http\Message\ServerRequestInterface;
use Zitadel\Auth\Dialect\ZitadelPrincipal;
use Zitadel\Auth\Internal\RefuseAll;
use Zitadel\Auth\Login\ZitadelRedirect;
use Zitadel\Auth\Session\ZitadelUserSession;

/**
 * Every guard must let the request pass, in order. Later guards see the principal of earlier ones.
 */
final readonly class ZitadelAllGuards implements ZitadelGuardInterface
{
    /** @var array<ZitadelGuardInterface> */
    private array $guards;

    public function __construct(ZitadelGuardInterface ...$guards)
    {
        $this->guards = $guards;
    }

    #[\Override]
    public function decide(ServerRequestInterface $request): ZitadelProceed|ZitadelRedirect|ZitadelRefuse
    {
        // Without a guard nothing was checked, so nothing passes.
        if ($this->guards === []) {
            return new RefuseAll()->decide($request);
        }
        $principal = null;
        $session = null;
        $cookies = [];
        $headers = [];
        foreach ($this->guards as $guard) {
            $result = $guard->decide($request);
            // A renewed session of an earlier guard must reach the browser with the redirect.
            if ($result instanceof ZitadelRedirect) {
                return new ZitadelRedirect($result->location, [...$cookies, ...$result->cookies]);
            }
            if ($result instanceof ZitadelRefuse) {
                return new ZitadelRefuse($result->status, $result->errorCode, $result->challenge, $result->problem, $result->headers, $result->previous, [...$cookies, ...$result->cookies]);
            }
            if ($result->principal !== null) {
                $principal = $result->principal;
                $request = $request->withAttribute(ZitadelPrincipal::class, $principal);
            }
            if ($result->session !== null) {
                $session = $result->session;
                $request = $request->withAttribute(ZitadelUserSession::class, $session);
            }
            $cookies = [...$cookies, ...$result->cookies];
            $headers = [...$headers, ...$result->headers];
        }

        return new ZitadelProceed($principal, $session, $cookies, $headers);
    }
}
