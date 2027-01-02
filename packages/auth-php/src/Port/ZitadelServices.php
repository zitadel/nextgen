<?php

declare(strict_types=1);

namespace Zitadel\Auth\Port;

use Psr\Clock\ClockInterface;
use Psr\Log\LoggerInterface;
use Random\CryptoSafeEngine;

/**
 * The shared parts that the parts of the library are built from.
 */
final readonly class ZitadelServices
{
    public function __construct(
        public ZitadelHttpClient $http,
        public ClockInterface $clock,
        public CryptoSafeEngine $random,
        public ZitadelCacheInterface $cache,
        public ZitadelLockerInterface $locker,
        public LoggerInterface $logger,
    ) {}
}
