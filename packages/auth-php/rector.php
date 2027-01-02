<?php

declare(strict_types=1);

use Rector\Config\RectorConfig;

// Finds old forms. Run it as a dry run; it must propose nothing.
return RectorConfig::configure()
    ->withPaths([__DIR__ . '/src', __DIR__ . '/tests', __DIR__ . '/spec', __DIR__ . '/examples/api/public', __DIR__ . '/examples/mcp/public', __DIR__ . '/examples/web/public'])
    ->withSkipPath(__DIR__ . '/tests/Types')
    ->withCache(__DIR__ . '/build/rector')
    ->withPhpSets(php85: true);
