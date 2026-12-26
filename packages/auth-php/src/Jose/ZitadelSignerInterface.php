<?php

declare(strict_types=1);

namespace Zitadel\Auth\Jose;

/**
 * Signs with a private key that may live outside the process, such as in a key service.
 */
interface ZitadelSignerInterface
{
    /** The JWS signature bytes. An ECDSA signature is the raw `r || s` form, not DER. */
    public function sign(string $data): string;

    public function publicKey(): ZitadelPublicKey;
}
