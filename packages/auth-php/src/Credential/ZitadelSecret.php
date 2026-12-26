<?php

declare(strict_types=1);

namespace Zitadel\Auth\Credential;

use Zitadel\Auth\Internal\RedactsValue;

/**
 * A secret. It prints as `[redacted]`; only `reveal` returns the text.
 */
final class ZitadelSecret implements \Stringable, \JsonSerializable
{
    use RedactsValue;

    private const string FIELD = 'secret';
}
