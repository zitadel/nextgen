<?php

declare(strict_types=1);

namespace Zitadel\Auth\Internal;

use Zitadel\Auth\Failure\ZitadelErrorCode;

/**
 * Why a token was not accepted.
 *
 * @internal
 */
final readonly class BindingRefusal
{
    /**
     * @param int $status 401, 503 when the check could not be done, or 429 when the caller holds too
     *                    many unexpired proofs
     * @param string $name the `error` of the challenge
     */
    public function __construct(
        public int $status,
        public string $name,
        public ZitadelErrorCode $code,
        public ?\Throwable $cause = null,
    ) {}
}
