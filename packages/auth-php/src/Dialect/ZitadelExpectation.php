<?php

declare(strict_types=1);

namespace Zitadel\Auth\Dialect;

use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Identifier\ZitadelAudience;
use Zitadel\Auth\Identifier\ZitadelIssuer;

/**
 * What a token must match: the issuer, one of the audiences and the type.
 */
final readonly class ZitadelExpectation
{
    /** @param non-empty-list<ZitadelAudience> $audiences */
    public function __construct(
        public ZitadelIssuer $issuer,
        public array $audiences,
        public string $tokenType = 'at+jwt',
    ) {
        self::requireAudiences($audiences);
    }

    /** @param list<ZitadelAudience> $audiences */
    private static function requireAudiences(array $audiences): void
    {
        // The type says non-empty, but code without a static check can still pass an empty list.
        if ($audiences === []) {
            throw new ZitadelConfigInvalidException('expectation.audiences', 'must not be empty');
        }
    }
}
