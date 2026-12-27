<?php

declare(strict_types=1);

namespace Zitadel\Auth\Symfony\Tests\Security;

use Zitadel\Auth\Credential\ZitadelSealer;
use Zitadel\Auth\Credential\ZitadelSecret;
use Zitadel\Auth\Internal\SystemClock;
use Zitadel\Auth\Port\ZitadelMemoryCache;
use Zitadel\Auth\Proof\ZitadelDPoPChecker;
use Zitadel\Auth\Proof\ZitadelProofCheckerInterface;
use Zitadel\Auth\Proof\ZitadelReplayGuard;

/** A DPoP checker that asks for its nonce. */
final class NonceChecker
{
    public static function sealer(): ZitadelSealer
    {
        return new ZitadelSealer([new ZitadelSecret(str_repeat('k', 32))]);
    }

    public static function create(): ZitadelProofCheckerInterface
    {
        return new ZitadelDPoPChecker(
            new ZitadelReplayGuard(new ZitadelMemoryCache()),
            new SystemClock(),
            window: new \DateInterval('PT60S'),
            nonce: self::sealer(),
        );
    }
}
