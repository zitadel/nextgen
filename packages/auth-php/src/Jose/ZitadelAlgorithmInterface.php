<?php

declare(strict_types=1);

namespace Zitadel\Auth\Jose;

/**
 * One JWS signature algorithm. Only asymmetric algorithms belong here.
 */
interface ZitadelAlgorithmInterface
{
    /** The `alg` header value. */
    public function name(): string;

    /** True only when the signature is right. An unusable key gives false. */
    public function verify(ZitadelPublicKey $key, string $data, string $signature): bool;
}
