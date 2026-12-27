<?php

declare(strict_types=1);

namespace Zitadel\Auth\Policy;

/**
 * The proof that an entry needs.
 */
enum ZitadelProof: string
{
    /** Only a DPoP-bound token with a valid proof passes (RFC 9449). */
    case DPoP = 'dpop';
}
