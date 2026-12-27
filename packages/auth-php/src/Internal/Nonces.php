<?php

declare(strict_types=1);

namespace Zitadel\Auth\Internal;

use Psr\Http\Message\ResponseInterface;

/**
 * The last `DPoP-Nonce` of each server.
 *
 * @internal
 */
final class Nonces
{
    /** @var array<string, string> */
    private array $held = [];

    public function get(string $server): ?string
    {
        return $this->held[$server] ?? null;
    }

    /** Keeps the nonce of an answer, and gives it; empty when it has none. */
    public function keep(string $server, ResponseInterface $response): string
    {
        $nonce = $response->getHeaderLine(Dpop::NONCE_HEADER);
        if ($nonce !== '') {
            $this->held[$server] = $nonce;
        }

        return $nonce;
    }
}
