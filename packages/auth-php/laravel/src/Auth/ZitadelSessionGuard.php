<?php

declare(strict_types=1);

namespace Zitadel\Auth\Laravel\Auth;

use Illuminate\Contracts\Auth\Authenticatable;
use Illuminate\Contracts\Auth\Guard;
use Illuminate\Http\Request;
use Zitadel\Auth\Dialect\ZitadelPrincipal;
use Zitadel\Auth\Failure\ZitadelTemporaryException;
use Zitadel\Auth\Internal\Binding;
use Zitadel\Auth\Internal\CrossSite;
use Zitadel\Auth\Laravel\ZitadelRequestAdapter;
use Zitadel\Auth\Session\ZitadelUserSession;
use Zitadel\Auth\ZitadelAuth;

/**
 * The guard driver `zitadel`, for `auth:zitadel`, `Auth::user()` and gates.
 *
 * It only reads: the session middleware renews, because only it can write the new cookies.
 */
final class ZitadelSessionGuard implements Guard
{
    private ?Authenticatable $resolved = null;

    /** The principal of the request when the user was resolved or set. */
    private ?ZitadelPrincipal $resolvedFor = null;

    public function __construct(
        private readonly ZitadelAuth $auth,
        private readonly ZitadelUserResolverInterface $users,
        private readonly ZitadelRequestAdapter $adapter,
        private Request $request,
    ) {}

    public function setRequest(Request $request): static
    {
        $this->request = $request;
        $this->resolved = null;

        return $this;
    }

    #[\Override]
    public function check(): bool
    {
        return $this->user() !== null;
    }

    #[\Override]
    public function guest(): bool
    {
        return !$this->check();
    }

    #[\Override]
    public function user(): ?Authenticatable
    {
        // A guard of a route can pass another caller after the user was asked for.
        $passed = $this->passed();
        if ($this->resolved === null || ($passed !== null && $passed !== $this->resolvedFor)) {
            $this->resolvedFor = $passed;
            $principal = $this->principal();
            $this->resolved = $principal === null ? null : $this->users->resolve($principal);
        }

        return $this->resolved;
    }

    #[\Override]
    public function id(): int|string|null
    {
        $id = $this->user()?->getAuthIdentifier();

        return is_int($id) || is_string($id) ? $id : null;
    }

    /**
     * Always false: ZITADEL checks passwords, the application never does.
     *
     * @param array<array-key, mixed> $credentials
     */
    #[\Override]
    public function validate(array $credentials = []): bool
    {
        return false;
    }

    #[\Override]
    public function hasUser(): bool
    {
        return $this->resolved !== null;
    }

    #[\Override]
    public function setUser(Authenticatable $user): static
    {
        $this->resolved = $user;
        $this->resolvedFor = $this->passed();

        return $this;
    }

    private function passed(): ?ZitadelPrincipal
    {
        $principal = $this->request->attributes->get(ZitadelPrincipal::class);

        return $principal instanceof ZitadelPrincipal ? $principal : null;
    }

    private function principal(): ?ZitadelPrincipal
    {
        // A session does not authenticate a write from another origin. A token leaves no session.
        $held = $this->request->attributes->get(ZitadelUserSession::class);
        if (($held instanceof ZitadelUserSession || $this->passed() === null) && CrossSite::writes($this->adapter->toPsr($this->request))) {
            return null;
        }
        $principal = $this->passed();
        if ($principal !== null) {
            return $principal;
        }
        $session = $this->request->attributes->get(ZitadelUserSession::class);
        $psr = $this->adapter->toPsr($this->request);
        if (!$this->request->attributes->has(ZitadelUserSession::class) && !Binding::carriesToken($psr) && ($this->auth->config->redirectUrl !== null || $this->auth->hosted)) {
            $session = $this->auth->sessions->load($psr);
        }

        if (!$session instanceof ZitadelUserSession) {
            return null;
        }
        try {
            $session->accessToken();
        } catch (ZitadelTemporaryException) {
            return null;
        }

        return $session->principal($this->auth->options->dialect);
    }
}
