<?php

declare(strict_types=1);

namespace Zitadel\Auth\Spec;

use Zitadel\Auth\Config\ZitadelLifetime;
use Zitadel\Auth\Credential\ZitadelSealer;
use Zitadel\Auth\Port\ZitadelHttpClient;
use Zitadel\Auth\Port\ZitadelMemoryCache;
use Zitadel\Auth\Testkit\ZitadelFixedClock;

/**
 * The parts that a spec builds its own parts from.
 */
final readonly class SpecParts
{
    public function __construct(
        public string $server,
        public ZitadelFixedClock $clock,
        public ZitadelHttpClient $http,
        public ZitadelMemoryCache $cache,
        public ZitadelSealer $sealer,
        public ZitadelLifetime $lifetime,
    ) {}
}
