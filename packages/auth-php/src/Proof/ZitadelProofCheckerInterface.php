<?php

declare(strict_types=1);

namespace Zitadel\Auth\Proof;

use Psr\Http\Message\ServerRequestInterface;
use Zitadel\Auth\Jose\ZitadelClaims;

/**
 * Checks the proof of a request.
 */
interface ZitadelProofCheckerInterface
{
    /**
     * @return array<string, string> the headers to add to the response
     * @throws \Zitadel\Auth\Failure\ZitadelAuthException when the proof is wrong
     */
    public function check(ServerRequestInterface $request, ZitadelClaims $claims): array;
}
