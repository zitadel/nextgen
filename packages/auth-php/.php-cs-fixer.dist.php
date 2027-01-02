<?php

declare(strict_types=1);

$finder = new PhpCsFixer\Finder()->in([__DIR__ . '/src', __DIR__ . '/tests', __DIR__ . '/spec', __DIR__ . '/examples/api/public', __DIR__ . '/examples/mcp/public', __DIR__ . '/examples/web/public']);

return new PhpCsFixer\Config()
    ->setRules(['@PER-CS3x0' => true, 'no_unused_imports' => true, 'ordered_imports' => true])
    ->setRiskyAllowed(false)
    ->setCacheFile(__DIR__ . '/build/php-cs-fixer.cache')
    ->setFinder($finder);
