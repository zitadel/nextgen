<?php

declare(strict_types=1);

namespace Zitadel\Auth\Proof;

use Psr\Http\Message\RequestInterface;
use Zitadel\Auth\Credential\ZitadelAccessToken;

/**
 * Adds a proof to a request. The nonce is the one that the server asked for.
 */
interface ZitadelProofSenderInterface
{
    public function prove(
        RequestInterface $request,
        #[\SensitiveParameter]
        ?ZitadelAccessToken $token,
        ?string $nonce = null,
    ): RequestInterface;
}
