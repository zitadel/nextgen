<?php

declare(strict_types=1);

namespace Zitadel\Auth\Spec;

use Psr\Log\AbstractLogger;

/**
 * Keeps every log line, so that a spec can read it and the run can check it for secrets.
 */
final class SpecLogger extends AbstractLogger
{
    /** @var list<string> */
    public array $lines = [];

    /** @param array<mixed> $context */
    #[\Override]
    public function log(mixed $level, string|\Stringable $message, array $context = []): void
    {
        $this->lines[] = $message . ' ' . print_r($context, true);
    }
}
