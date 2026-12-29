<?php

declare(strict_types=1);

namespace Zitadel\Auth\Metadata;

use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Failure\ZitadelIssuerMismatchException;
use Zitadel\Auth\Failure\ZitadelServerRefusedException;
use Zitadel\Auth\Identifier\ZitadelIssuer;
use Zitadel\Auth\Internal\Address;
use Zitadel\Auth\Internal\Json;

/**
 * The metadata of the login server (RFC 8414, OpenID Connect Discovery).
 */
final readonly class ZitadelServerMetadata
{
    /** @param array<string, mixed> $values the whole document */
    private function __construct(
        public ZitadelIssuer $issuer,
        public array $values,
    ) {}

    /**
     * @param array<string, mixed> $values
     * @throws ZitadelConfigInvalidException when the configured issuer is the document's issuer with one trailing slash added
     * @throws ZitadelIssuerMismatchException when the document names another issuer
     */
    public static function fromArray(ZitadelIssuer $expected, array $values): self
    {
        $named = $values['issuer'] ?? null;
        if ($named !== $expected->value) {
            if (is_string($named) && str_ends_with($expected->value, '/') && $named === substr($expected->value, 0, -1)) {
                throw new ZitadelConfigInvalidException('issuer', 'differs from the server only by a trailing slash');
            }
            throw new ZitadelIssuerMismatchException('The metadata names another issuer.');
        }

        foreach ($values as $name => $value) {
            if ((str_ends_with($name, '_endpoint') || $name === 'jwks_uri') && !self::isSafe($value)) {
                throw new ZitadelServerRefusedException(sprintf('The address "%s" of the server does not use https.', $name));
            }
        }

        return new self($expected, $values);
    }

    private static function isSafe(mixed $value): bool
    {
        $uri = is_string($value) ? \Uri\Rfc3986\Uri::parse($value) : null;
        $host = $uri?->getHost();

        return $host !== null && $host !== ''
            && ($uri->getScheme() === 'https' || ($uri->getScheme() === 'http' && Address::isLoopback($host)));
    }

    /**
     * The address of one endpoint, such as `token_endpoint`.
     *
     * @throws ZitadelServerRefusedException when the server does not offer it
     */
    public function endpoint(string $name): \Uri\Rfc3986\Uri
    {
        $value = $this->values[$name] ?? null;
        $uri = is_string($value) ? \Uri\Rfc3986\Uri::parse($value) : null;
        if ($uri === null || $uri->getHost() === null) {
            throw new ZitadelServerRefusedException(sprintf('The server does not offer "%s".', $name));
        }

        return $uri;
    }

    public function has(string $name): bool
    {
        return isset($this->values[$name]);
    }

    /** True for RFC 9207: the server names itself in each authorization answer. */
    public function sendsIssuerInAnswer(): bool
    {
        return ($this->values['authorization_response_iss_parameter_supported'] ?? false) === true;
    }

    /** @return list<string> */
    public function strings(string $name): array
    {
        return Json::strings($this->values[$name] ?? null);
    }
}
