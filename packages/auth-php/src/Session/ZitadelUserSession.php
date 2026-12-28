<?php

declare(strict_types=1);

namespace Zitadel\Auth\Session;

use Psr\Clock\ClockInterface;
use Zitadel\Auth\Credential\ZitadelAccessToken;
use Zitadel\Auth\Dialect\ZitadelDialectInterface;
use Zitadel\Auth\Dialect\ZitadelPrincipal;
use Zitadel\Auth\Failure\ZitadelLoginRequiredException;
use Zitadel\Auth\Failure\ZitadelTemporaryException;
use Zitadel\Auth\Failure\ZitadelTryAgainException;
use Zitadel\Auth\Grant\ZitadelTokenSet;
use Zitadel\Auth\Identifier\ZitadelProjectId;
use Zitadel\Auth\Identifier\ZitadelResourceUrl;
use Zitadel\Auth\Identifier\ZitadelScope;
use Zitadel\Auth\Identifier\ZitadelServerSessionId;
use Zitadel\Auth\Identifier\ZitadelSessionId;
use Zitadel\Auth\Identifier\ZitadelTeamId;
use Zitadel\Auth\Identifier\ZitadelUserId;
use Zitadel\Auth\Jose\ZitadelClaims;

/**
 * The login of one person. It is pure data: no method does I/O.
 */
final readonly class ZitadelUserSession
{
    /**
     * @param list<string> $amr
     * @param array<string, ?ZitadelTokenSet> $resources the APIs that the login asked for, by their
     *                                                  address, each with its token or null
     * @param array<string, ZitadelProjectId> $resourceProjects the ZITADEL v4 project of an API
     * @param int $chunks the number of cookie chunks that the request held
     * @param bool $stored true when the session was loaded, so saving must not create it again
     * @param \Throwable|null $unavailable why a renewal failed for a short time
     * @param string|null $identifier names the user; only the hosted session knows it, `identifierProperty`
     *                                and `display`. Show the display, else the identifier, else the user ID.
     */
    public function __construct(
        public ZitadelSessionId $id,
        public ZitadelUserId $userId,
        public ZitadelTokenSet $tokens,
        public int $createdAt,
        public int $lastUsed,
        private ClockInterface $clock,
        public ?ZitadelServerSessionId $serverSessionId = null,
        public ?ZitadelTeamId $team = null,
        public ?int $authTime = null,
        public ?string $acr = null,
        public array $amr = [],
        public ?ZitadelUserId $actor = null,
        public ZitadelClaims $claims = new ZitadelClaims([]),
        public array $resources = [],
        public int $chunks = 0,
        public bool $stored = false,
        public ?\Throwable $unavailable = null,
        public array $resourceProjects = [],
        public ?string $identifier = null,
        public ?string $identifierProperty = null,
        public ?string $display = null,
    ) {}

    /**
     * @throws ZitadelTryAgainException when the token expired and another renewal may still succeed
     * @throws ZitadelTemporaryException when it expired and the last renewal failed for a short time
     */
    public function accessToken(): ZitadelAccessToken
    {
        return $this->token($this->tokens);
    }

    /**
     * @throws ZitadelLoginRequiredException when there is no token for this API
     */
    public function accessTokenFor(ZitadelResourceUrl $resource): ZitadelAccessToken
    {
        return $this->token($this->resources[$resource->value] ?? throw new ZitadelLoginRequiredException());
    }

    public function principal(ZitadelDialectInterface $dialect): ZitadelPrincipal
    {
        // A session always comes from the login of a person.
        $claims = [
            ...$this->claims->all(),
            'sub' => $this->userId->value,
            'sid' => $this->serverSessionId->value ?? $this->id->value,
            ...($this->acr === null ? [] : ['acr' => $this->acr]),
            ...($this->amr === [] ? [] : ['amr' => $this->amr]),
            ...($this->authTime === null ? [] : ['auth_time' => $this->authTime]),
            ...($this->actor === null ? [] : ['act' => ['sub' => $this->actor->value]]),
        ];

        // The ID token does not name the granted scopes. The token set does.
        if (!isset($claims['scope']) && $this->tokens->scopes !== []) {
            $claims['scope'] = implode(' ', array_map(static fn(ZitadelScope $s): string => $s->value, $this->tokens->scopes));
        }

        $principal = $dialect->principal(new ZitadelClaims($claims))->withToken($this->tokens->accessToken);

        return $this->team === null ? $principal : $principal->withTeam($this->team);
    }

    #[\NoDiscard]
    public function withTokens(ZitadelTokenSet $tokens): self
    {
        return clone($this, ['tokens' => $tokens]);
    }

    /** Records an API that the login asked for. It has no token yet. */
    #[\NoDiscard]
    public function withResource(ZitadelResourceUrl $resource, ?ZitadelProjectId $project = null): self
    {
        return clone($this, [
            'resources' => [...$this->resources, $resource->value => $this->resources[$resource->value] ?? null],
            'resourceProjects' => $project === null
                ? $this->resourceProjects
                : [...$this->resourceProjects, $resource->value => $project],
        ]);
    }

    #[\NoDiscard]
    public function withResourceTokens(ZitadelResourceUrl $resource, ZitadelTokenSet $tokens): self
    {
        return clone($this, ['resources' => [...$this->resources, $resource->value => $tokens]]);
    }

    #[\NoDiscard]
    public function withLastUsed(int $lastUsed): self
    {
        return clone($this, ['lastUsed' => $lastUsed]);
    }

    #[\NoDiscard]
    public function withTeam(?ZitadelTeamId $team): self
    {
        return clone($this, ['team' => $team]);
    }

    #[\NoDiscard]
    public function withStored(int $chunks = 0): self
    {
        return clone($this, ['stored' => true, 'chunks' => $chunks]);
    }

    #[\NoDiscard]
    public function withUnavailable(\Throwable $unavailable): self
    {
        return clone($this, ['unavailable' => $unavailable]);
    }

    /** @return array<string, mixed> */
    public function __debugInfo(): array
    {
        return ['id' => '[redacted]', 'userId' => $this->userId->value, 'team' => $this->team?->value];
    }

    private function token(ZitadelTokenSet $set): ZitadelAccessToken
    {
        if ($set->expiresAt !== null && $set->expiresAt <= $this->clock->now()->getTimestamp()) {
            throw $this->unavailable ?? new ZitadelTryAgainException('The access token is being renewed.');
        }

        return $set->accessToken;
    }
}
