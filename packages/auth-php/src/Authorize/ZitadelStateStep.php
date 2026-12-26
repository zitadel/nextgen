<?php

declare(strict_types=1);

namespace Zitadel\Auth\Authorize;

use Random\CryptoSafeEngine;
use Random\Randomizer;
use Zitadel\Auth\Failure\ZitadelCallbackInvalidException;
use Zitadel\Auth\Internal\Base64Url;

/**
 * A new `state` and `nonce` for each login, and the state check of the callback.
 */
final readonly class ZitadelStateStep implements ZitadelAuthorizeStepInterface
{
    public function __construct(private CryptoSafeEngine $random) {}

    #[\Override]
    public function prepare(ZitadelAuthorizeRequest $request): ZitadelAuthorizeRequest
    {
        $randomizer = new Randomizer($this->random);
        $state = Base64Url::encode($randomizer->getBytes(32));
        $nonce = Base64Url::encode($randomizer->getBytes(32));

        return $request->withState($state)->withNonce($nonce)
            ->withParameter('state', $state)->withParameter('nonce', $nonce);
    }

    #[\Override]
    public function accept(ZitadelAuthorizeAnswer $answer): ZitadelAuthorizeAnswer
    {
        if (!hash_equals($answer->state, $answer->parameter('state') ?? '')) {
            throw new ZitadelCallbackInvalidException('The state does not match.');
        }

        return $answer;
    }
}
