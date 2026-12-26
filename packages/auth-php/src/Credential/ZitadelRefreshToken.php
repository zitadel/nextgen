<?php

declare(strict_types=1);

namespace Zitadel\Auth\Credential;

use Zitadel\Auth\Internal\RedactsValue;

/**
 * A refresh token. It prints as `[redacted]`; only `reveal` returns the text.
 */
final class ZitadelRefreshToken implements \Stringable, \JsonSerializable
{
    use RedactsValue;

    private const string FIELD = 'refreshToken';
}
