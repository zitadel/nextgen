<?php

declare(strict_types=1);

namespace Zitadel\Auth\Authorize;

use Random\CryptoSafeEngine;
use Random\Randomizer;
use Zitadel\Auth\Failure\ZitadelCallbackInvalidException;
use Zitadel\Auth\Internal\Base64Url;

/**
 * PKCE with `S256` (RFC 7636).
 */
final readonly class ZitadelPkceStep implements ZitadelAuthorizeStepInterface
{
    public function __construct(private CryptoSafeEngine $random) {}

    #[\Override]
    public function prepare(ZitadelAuthorizeRequest $request): ZitadelAuthorizeRequest
    {
        $verifier = Base64Url::encode(new Randomizer($this->random)->getBytes(32));

        return $request
            ->withVerifier($verifier)
            ->withParameter('code_challenge', Base64Url::encode(hash('sha256', $verifier, true)))
            ->withParameter('code_challenge_method', 'S256');
    }

    #[\Override]
    public function accept(ZitadelAuthorizeAnswer $answer): ZitadelAuthorizeAnswer
    {
        // Without the verifier of the attempt the code cannot be exchanged.
        if (($answer->verifier ?? '') === '') {
            throw new ZitadelCallbackInvalidException('The login has no PKCE verifier.', standard: 'RFC 7636');
        }

        return $answer;
    }
}
