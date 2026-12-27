<?php

declare(strict_types=1);

namespace Zitadel\Auth\Policy;

use Zitadel\Auth\Failure\ZitadelConfigInvalidException;

/**
 * Sends the user to a page of the MCP server during a tool call.
 */
final readonly class ZitadelUrlQuestion
{
    private const int MAX_SECONDS = 3600;

    /** @param string $path a path on the origin of the MCP server */
    public function __construct(
        public string $path,
        public string $message,
        public int $lifeSeconds = 600,
    ) {
        if (
            !str_starts_with($path, '/') || str_starts_with($path, '//') || str_contains($path, '\\')
            || preg_match('/[\x00-\x20\x7F#]/', $path) === 1
            || $message === '' || $lifeSeconds < 1 || $lifeSeconds > self::MAX_SECONDS
        ) {
            throw new ZitadelConfigInvalidException('question', 'needs a local path, a message and at most one hour');
        }
    }
}
