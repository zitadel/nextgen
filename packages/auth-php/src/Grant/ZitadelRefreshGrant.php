<?php

declare(strict_types=1);

namespace Zitadel\Auth\Grant;

use Zitadel\Auth\Credential\ZitadelRefreshToken;
use Zitadel\Auth\Identifier\ZitadelResourceUrl;
use Zitadel\Auth\Identifier\ZitadelScope;
use Zitadel\Auth\Internal\Grants;

/**
 * Renews tokens with a refresh token.
 */
final readonly class ZitadelRefreshGrant implements ZitadelGrantInterface
{
    /** @param list<ZitadelScope> $scopes */
    public function __construct(
        public ZitadelRefreshToken $refreshToken,
        public array $scopes = [],
        public ?ZitadelResourceUrl $resource = null,
    ) {}

    #[\Override]
    public function parameters(): array
    {
        return [
            'grant_type' => 'refresh_token',
            'refresh_token' => $this->refreshToken->reveal(),
            ...Grants::optional($this->scopes, $this->resource),
        ];
    }
}
