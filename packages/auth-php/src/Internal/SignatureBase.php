<?php

declare(strict_types=1);

namespace Zitadel\Auth\Internal;

use Psr\Http\Message\RequestInterface;

/**
 * The signature base of RFC 9421, for a request on the client or the server side.
 *
 * @internal
 */
final readonly class SignatureBase
{
    private const int MAX_BYTES = 65_536;

    /**
     * @param list<string> $names the covered components
     * @return string|null null when a component is unknown or missing, or the data is too long
     */
    public static function build(RequestInterface $request, array $names, string $parameters): ?string
    {
        $uri = $request->getUri();
        $base = '';
        foreach ($names as $name) {
            $value = match (true) {
                $name === '@method' => $request->getMethod(),
                $name === '@authority' => strtolower($request->hasHeader('Host') ? $request->getHeaderLine('Host') : $uri->getAuthority()),
                $name === '@path' => $uri->getPath() === '' ? '/' : $uri->getPath(),
                $name === '@query' => '?' . $uri->getQuery(),
                !str_starts_with($name, '@') && $request->hasHeader($name)
                    => implode(', ', array_map(trim(...), $request->getHeader($name))),
                default => null,
            };
            if ($value === null || strlen($base) + strlen($value) > self::MAX_BYTES) {
                return null;
            }
            $base .= '"' . $name . '": ' . $value . "\n";
        }

        return strlen($base) + strlen($parameters) > self::MAX_BYTES ? null : $base . '"@signature-params": ' . $parameters;
    }

    /** The `Content-Digest` of RFC 9530. */
    public static function digest(string $body): string
    {
        return 'sha-256=:' . base64_encode(hash('sha256', $body, true)) . ':';
    }

    /** Reads the body and leaves it readable. Null when it is too long or cannot be read again. */
    public static function body(RequestInterface $request): ?string
    {
        $stream = $request->getBody();
        if (!$stream->isSeekable()) {
            return $stream->getSize() === 0 ? '' : null;
        }
        $stream->rewind();
        $body = '';
        while (!$stream->eof() && strlen($body) <= 1_048_576) {
            $body .= $stream->read(8192);
        }
        $stream->rewind();

        return strlen($body) > 1_048_576 ? null : $body;
    }

    /** The RFC 9421 name of a JWS algorithm. */
    public static function algorithm(?string $jws): ?string
    {
        return match ($jws) {
            'RS256' => 'rsa-v1_5-sha256',
            'ES256' => 'ecdsa-p256-sha256',
            'ES384' => 'ecdsa-p384-sha384',
            'EdDSA' => 'ed25519',
            default => null,
        };
    }
}
