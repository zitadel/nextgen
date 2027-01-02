<?php

declare(strict_types=1);

namespace Zitadel\Auth\Grant;

use Zitadel\Auth\Credential\ZitadelAccessToken;
use Zitadel\Auth\Credential\ZitadelRefreshToken;

/**
 * Cancels a token at once (RFC 7009).
 */
final readonly class ZitadelRevocation
{
    public function __construct(private ZitadelTokenClient $client) {}

    public function revoke(#[\SensitiveParameter] ZitadelAccessToken|ZitadelRefreshToken $token): void
    {
        $this->client->revoke($token->reveal(), $token instanceof ZitadelRefreshToken ? 'refresh_token' : 'access_token');
    }
}
