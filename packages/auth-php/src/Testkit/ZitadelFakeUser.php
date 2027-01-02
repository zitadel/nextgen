<?php

declare(strict_types=1);

namespace Zitadel\Auth\Testkit;

use Psr\Http\Message\ServerRequestFactoryInterface;
use Psr\Http\Message\ServerRequestInterface;
use Zitadel\Auth\Credential\ZitadelAccessToken;
use Zitadel\Auth\Dialect\ZitadelPrincipal;
use Zitadel\Auth\Dialect\ZitadelV5Dialect;
use Zitadel\Auth\Identifier\ZitadelRole;
use Zitadel\Auth\Identifier\ZitadelScope;
use Zitadel\Auth\Identifier\ZitadelTeamId;
use Zitadel\Auth\Identifier\ZitadelUserId;
use Zitadel\Auth\Jose\ZitadelJwt;
use Zitadel\Auth\Session\ZitadelUserSession;

/**
 * A made-up user of the fake issuer, or with `asService()` a service.
 */
final readonly class ZitadelFakeUser
{
    /**
     * @param \Closure(self, string): ZitadelAccessToken $sign gives a token for an audience
     * @param \Closure(self): ZitadelUserSession $login gives a session of the user
     * @param list<ZitadelRole> $roles
     * @param list<ZitadelScope> $scopes
     */
    public function __construct(
        public ZitadelUserId $id,
        private \Closure $sign,
        private \Closure $login,
        public array $roles = [],
        public ?ZitadelTeamId $team = null,
        public array $scopes = [],
        public bool $service = false,
        public bool $mfa = false,
    ) {}

    /** Says that the user logged in with two factors. */
    #[\NoDiscard]
    public function withMfa(): self
    {
        return clone($this, ['mfa' => true]);
    }

    #[\NoDiscard]
    public function withRole(ZitadelRole $role): self
    {
        return clone($this, ['roles' => [...$this->roles, $role]]);
    }

    /** The active team of the user. */
    #[\NoDiscard]
    public function inTeam(ZitadelTeamId $team): self
    {
        return clone($this, ['team' => $team]);
    }

    #[\NoDiscard]
    public function withScope(ZitadelScope $scope): self
    {
        return clone($this, ['scopes' => [...$this->scopes, $scope]]);
    }

    /** Makes the caller a service, which has a token and no session. */
    #[\NoDiscard]
    public function asService(): self
    {
        return clone($this, ['service' => true]);
    }

    public function token(string $audience): ZitadelAccessToken
    {
        return ($this->sign)($this, $audience);
    }

    /**
     * A request of this caller: it has a token for the address of the request and, for a user,
     * the session that the guards read, or for a service its principal.
     */
    public function request(ServerRequestFactoryInterface $factory, string $method, string $path): ServerRequestInterface
    {
        $request = $factory->createServerRequest($method, $path)
            ->withHeader('Authorization', 'Bearer ' . $this->token($path)->reveal());

        return $this->service
            ? $request->withAttribute(ZitadelPrincipal::class, new ZitadelV5Dialect()->principal(
                ZitadelJwt::parse($this->token($path)->reveal())->claims,
            ))
            : $request->withAttribute(ZitadelUserSession::class, ($this->login)($this));
    }
}
