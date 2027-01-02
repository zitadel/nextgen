<?php

declare(strict_types=1);

namespace Zitadel\Auth\Dialect;

use Zitadel\Auth\Credential\ZitadelAccessToken;
use Zitadel\Auth\Identifier\ZitadelClientId;
use Zitadel\Auth\Identifier\ZitadelRole;
use Zitadel\Auth\Identifier\ZitadelScope;
use Zitadel\Auth\Identifier\ZitadelTeamId;
use Zitadel\Auth\Identifier\ZitadelUserId;
use Zitadel\Auth\Jose\ZitadelClaims;

/**
 * The caller of a request. Printing or encoding it never shows the token.
 */
final readonly class ZitadelPrincipal implements \JsonSerializable
{
    /**
     * @param array<array-key, list<string>> $roles team IDs by role name
     * @param list<ZitadelScope> $scopes
     * @param list<string> $amr
     * @param int|null $authTime when the person logged in, in seconds
     */
    public function __construct(
        public ZitadelPrincipalKind $kind,
        public ZitadelUserId $id,
        public ZitadelClaims $claims,
        public ?ZitadelTeamId $team = null,
        private array $roles = [],
        public array $scopes = [],
        public ?ZitadelClientId $clientId = null,
        public ?string $acr = null,
        public array $amr = [],
        public ?int $authTime = null,
        public ?ZitadelUserId $actor = null,
        public ?ZitadelAccessToken $token = null,
    ) {}

    /** The same caller in another team. */
    #[\NoDiscard]
    public function withTeam(ZitadelTeamId $team): self
    {
        return clone($this, ['team' => $team]);
    }

    #[\NoDiscard]
    public function withToken(ZitadelAccessToken $token): self
    {
        return clone($this, ['token' => $token]);
    }

    /**
     * The roles, in one team or in any.
     *
     * @return list<ZitadelRole>
     */
    public function roles(?ZitadelTeamId $team = null): array
    {
        $names = [];
        foreach ($this->roles as $role => $teams) {
            if ($team === null || in_array($team->value, $teams, true)) {
                $names[] = (string) $role;
            }
        }
        sort($names);

        return array_map(static fn(string $name): ZitadelRole => new ZitadelRole($name), $names);
    }

    public function claims(): ZitadelClaims
    {
        return $this->claims;
    }

    /**
     * True when the caller has the role in the team. No team means any team, so a check of
     * access passes the active team of the token and refuses when there is none.
     */
    public function hasRole(ZitadelRole $role, ?ZitadelTeamId $team = null): bool
    {
        $teams = $this->roles[$role->value] ?? null;

        return $teams !== null && ($team === null || in_array($team->value, $teams, true));
    }

    public function hasScope(ZitadelScope $scope): bool
    {
        return array_any($this->scopes, static fn(ZitadelScope $held): bool => $held->value === $scope->value);
    }

    /** @return array<string, mixed> */
    #[\Override]
    public function jsonSerialize(): array
    {
        return [
            'kind' => $this->kind->value,
            'id' => $this->id->value,
            'team' => $this->team?->value,
            'roles' => array_map(static fn(ZitadelRole $role): string => $role->value, $this->roles()),
            'scopes' => array_map(static fn(ZitadelScope $scope): string => $scope->value, $this->scopes),
            'clientId' => $this->clientId?->value,
            'actor' => $this->actor?->value,
        ];
    }

    /** @return array<string, mixed> */
    public function __debugInfo(): array
    {
        return $this->jsonSerialize();
    }
}
