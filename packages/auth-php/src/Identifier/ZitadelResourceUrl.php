<?php

declare(strict_types=1);

namespace Zitadel\Auth\Identifier;

use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Internal\Address;

/**
 * The address of one API, and the audience of its tokens.
 *
 * The library never adds or strips a slash. Only `https` is accepted, and `http` on a loopback host.
 */
final readonly class ZitadelResourceUrl implements \Stringable
{
    /** The text as it was written. */
    public string $value;

    /**
     * @throws ZitadelConfigInvalidException when the address is not acceptable
     */
    public function __construct(#[\SensitiveParameter] \Uri\Rfc3986\Uri|string $value)
    {
        $text = is_string($value) ? $value : $value->toRawString();
        $uri = \Uri\Rfc3986\Uri::parse($text);
        $host = $uri?->getHost();
        if ($uri === null || $host === null || $host === '' || $uri->getRawFragment() !== null) {
            throw new ZitadelConfigInvalidException('resourceUrl', 'is not an absolute address without a fragment');
        }
        if ($uri->getRawUserInfo() !== null) {
            throw new ZitadelConfigInvalidException('resourceUrl', 'must not hold a user name or a password');
        }
        $loopback = Address::isLoopback($host);
        if ($uri->getScheme() !== 'https' && !($uri->getScheme() === 'http' && $loopback)) {
            throw new ZitadelConfigInvalidException('resourceUrl', 'must use https');
        }
        $this->value = $text;
    }

    #[\Override]
    public function __toString(): string
    {
        return $this->value;
    }
}
