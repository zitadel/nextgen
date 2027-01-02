<?php

declare(strict_types=1);

namespace Zitadel\Auth\Symfony\Spec;

use Symfony\Component\Cache\Adapter\FilesystemAdapter;

/** A cache pool on disk, with a folder of its own for each run. */
final class SpecPool extends FilesystemAdapter
{
    public function __construct()
    {
        parent::__construct('spec', 0, dirname(__DIR__) . '/build/pool-' . getmypid());
    }
}
