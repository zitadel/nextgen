<?php

declare(strict_types=1);

namespace Zitadel\Auth\Login;

/**
 * Accepts only addresses of the application, so a login never ends on another site.
 */
final class ZitadelReturnTo
{
    /**
     * Returns the path, query and fragment, or null for every form that a browser could read as
     * another site.
     *
     * @param \Uri\Rfc3986\Uri|null $origin the address of the application; without it only paths pass
     */
    public static function parse(string $value, ?\Uri\Rfc3986\Uri $origin = null): ?string
    {
        if ($value === '' || $value !== trim($value) || preg_match('/[\x00-\x1F\x7F\\\\]/', $value) === 1) {
            return null;
        }
        $uri = \Uri\Rfc3986\Uri::parse($value);
        if ($uri === null || $uri->getRawUserInfo() !== null) {
            return null;
        }
        if ($uri->getScheme() !== null || $uri->getRawHost() !== null) {
            $same = $origin !== null && $uri->getScheme() === $origin->getScheme()
                && strcasecmp($uri->getRawHost() ?? '', $origin->getRawHost() ?? '') === 0
                && self::port($uri) === self::port($origin);
            if (!$same) {
                return null;
            }
        }
        $path = $uri->getRawPath();
        if (!str_starts_with($path, '/') || str_starts_with($path, '//') || self::leavesSite($path)) {
            return null;
        }
        $query = $uri->getRawQuery();
        $fragment = $uri->getRawFragment();

        return $path . ($query === null ? '' : '?' . $query) . ($fragment === null ? '' : '#' . $fragment);
    }

    /**
     * The port of an address, or null for the default one of its scheme.
     *
     * @internal
     */
    public static function port(\Uri\Rfc3986\Uri $uri): ?int
    {
        $default = match ($uri->getScheme()) {
            'https' => 443,
            'http' => 80,
            default => null,
        };

        return $uri->getPort() === $default ? null : $uri->getPort();
    }

    /** True when a browser would read the path, without its dot segments, as another site. */
    private static function leavesSite(string $path): bool
    {
        $read = \Uri\WhatWg\Url::parse($path, new \Uri\WhatWg\Url('http://app.invalid/'));
        $normalized = rawurldecode($read?->getPath() ?? '//');

        return preg_match('//u', $normalized) !== 1 || str_starts_with($normalized, '//') || str_starts_with($normalized, '/\\');
    }
}
