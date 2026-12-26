<?php

declare(strict_types=1);

namespace Zitadel\Auth\Failure;

/**
 * One `WWW-Authenticate` challenge, as in RFC 6750 and RFC 9470.
 *
 * Scope names and `acr_values` stay wire strings.
 */
final readonly class ZitadelChallenge
{
    /**
     * @param non-empty-string $scheme such as `Bearer` or `DPoP`
     * @param array<string, string> $parameters the auth parameters, by lower-case name
     * @throws ZitadelConfigInvalidException when a name or value cannot go into a header
     */
    public function __construct(
        public string $scheme = 'Bearer',
        public array $parameters = [],
    ) {
        if (preg_match('/^[A-Za-z0-9!#$%&\'*+.^_`|~-]+$/D', $scheme) !== 1) {
            throw new ZitadelConfigInvalidException('challenge.scheme', 'is not a token');
        }
        foreach ($parameters as $name => $value) {
            if (preg_match('/^[a-z0-9_-]+$/D', $name) !== 1 || preg_match('/[\x00-\x1F\x7F]/', $value) === 1) {
                throw new ZitadelConfigInvalidException('challenge.parameters', 'holds an unsafe name or value');
            }
        }
    }

    /** The header value, with every parameter as a quoted string. */
    public function toHeader(): string
    {
        $parts = [];
        foreach ($this->parameters as $name => $value) {
            $parts[] = $name . '="' . addcslashes($value, '"\\') . '"';
        }

        return $parts === [] ? $this->scheme : $this->scheme . ' ' . implode(', ', $parts);
    }

    /**
     * Reads a header value that holds one challenge. Returns null when it is unreadable,
     * repeats a parameter, or holds more than one challenge.
     */
    public static function fromHeader(string $header): ?self
    {
        if (preg_match('/^\s*([A-Za-z0-9!#$%&\'*+.^_`|~-]+)(?:[ \t]+(.*?))?\s*$/sD', $header, $match) !== 1) {
            return null;
        }
        $rest = $match[2] ?? '';
        $pattern = '/\G[ \t]*([A-Za-z0-9_-]+)[ \t]*=[ \t]*(?:"((?:[^"\\\\]|\\\\.)*)"|([^\s,"]+))[ \t]*(?:,|$)/';
        $parameters = [];
        $offset = 0;
        while ($offset < strlen($rest)) {
            if (preg_match($pattern, $rest, $pair, PREG_UNMATCHED_AS_NULL, $offset) !== 1) {
                return null;
            }
            $name = strtolower($pair[1]);
            if (isset($parameters[$name])) {
                return null;
            }
            $parameters[$name] = isset($pair[2])
                ? (string) preg_replace('/\\\\(.)/', '$1', $pair[2])
                : (string) $pair[3];
            $offset += strlen($pair[0]);
        }

        try {
            return new self($match[1], $parameters);
        } catch (ZitadelConfigInvalidException) {
            return null;
        }
    }
}
