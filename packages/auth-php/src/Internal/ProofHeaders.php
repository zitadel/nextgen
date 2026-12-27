<?php

declare(strict_types=1);

namespace Zitadel\Auth\Internal;

/**
 * The headers that the answer to a refused proof carries, such as a new `DPoP-Nonce`. It is the
 * previous exception of the refusal.
 *
 * @internal
 */
final class ProofHeaders extends \RuntimeException
{
    /** @param array<string, string> $headers */
    public function __construct(public readonly array $headers)
    {
        parent::__construct('The answer carries headers.');
    }
}
