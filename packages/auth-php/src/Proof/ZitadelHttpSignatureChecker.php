<?php

declare(strict_types=1);

namespace Zitadel\Auth\Proof;

use Psr\Clock\ClockInterface;
use Psr\Http\Message\ServerRequestInterface;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Failure\ZitadelProofInvalidException;
use Zitadel\Auth\Failure\ZitadelProofRepeatedException;
use Zitadel\Auth\Internal\SignatureBase;
use Zitadel\Auth\Jose\ZitadelClaims;
use Zitadel\Auth\Jose\ZitadelPublicKey;
use Zitadel\Auth\Jose\ZitadelStandardAlgorithms;
use Zitadel\Auth\Jose\ZitadelThumbprint;

/**
 * Checks an HTTP message signature. It must cover the method, the address, the token and the
 * digest of the body, also of an empty one, except for a GET or HEAD without a body. A
 * multipart request is refused.
 */
final readonly class ZitadelHttpSignatureChecker implements ZitadelProofCheckerInterface
{
    /** An attacker writes the list, and the data is built before the signature is checked. */
    private const int MAX_COMPONENTS = 32;

    private int $maxAgeSeconds;

    /**
     * @param list<ZitadelPublicKey> $keys the keys of the accepted senders
     * @param ZitadelReplayGuard $replayGuard refuses a signature that was used before; its cache
     *                                        must be shared by all servers and live longer than one
     *                                        request
     */
    public function __construct(
        private array $keys,
        private ClockInterface $clock,
        private ZitadelReplayGuard $replayGuard,
        ?\DateInterval $maxAge = null,
    ) {
        if ($keys === []) {
            throw new ZitadelConfigInvalidException('keys', 'must not be empty');
        }
        $this->maxAgeSeconds = $maxAge === null ? 60 : new \DateTimeImmutable('@0')->add($maxAge)->getTimestamp();
    }

    #[\Override]
    public function bindsKey(): bool
    {
        return true;
    }

    #[\Override]
    public function check(ServerRequestInterface $request, ZitadelClaims $claims): array
    {
        $invalid = new ZitadelProofInvalidException('The signature of the request is not accepted.');
        if (
            preg_match('/^sig1=(\(((?:"[^"\\\\ ]+" ?)*)\)((?:;[a-z]+=(?:"[^"\\\\]*"|\d+))*))$/D', $request->getHeaderLine('Signature-Input'), $input) !== 1
            || preg_match('#^sig1=:([A-Za-z0-9+/]+={0,2}):$#D', $request->getHeaderLine('Signature'), $signed) !== 1
        ) {
            throw $invalid;
        }
        preg_match_all('/"([^"]+)"/', $input[2], $names);
        // A header is named without regard to case, so each name is taken once.
        if (count($names[1]) > self::MAX_COMPONENTS || count(array_unique(array_map(strtolower(...), $names[1]))) !== count($names[1])) {
            throw $invalid;
        }
        preg_match_all('/;([a-z]+)=(?:"([^"]*)"|(\d+))/', $input[3], $matches, PREG_SET_ORDER);
        $parameters = [];
        // The time of creation is a number, never a quoted text.
        $created = 0;
        foreach ($matches as $match) {
            $parameters[$match[1]] = $match[3] ?? $match[2] ?? '';
            if ($match[1] === 'created') {
                $created = (int) ($match[3] ?? 0);
            }
        }
        // PHP does not give the bytes of a multipart body, so no digest of it can be checked.
        if (str_starts_with(strtolower(trim($request->getHeaderLine('Content-Type'))), 'multipart/')) {
            throw $invalid;
        }
        $body = SignatureBase::body($request) ?? throw $invalid;
        $required = ['@method', '@authority', '@path', '@query'];
        if ($request->hasHeader('Authorization')) {
            $required[] = 'authorization';
        }
        // An empty body has a digest too, or a removed body would pass. Only a GET or HEAD that
        // was signed without one has none, and then no body either.
        if ($body !== '' || $request->hasHeader('Content-Digest') || in_array('content-digest', $names[1], true) || !in_array($request->getMethod(), ['GET', 'HEAD'], true)) {
            $required[] = 'content-digest';
            if (!hash_equals(SignatureBase::digest($body), $request->getHeaderLine('Content-Digest'))) {
                throw $invalid;
            }
        }
        // The signer can end its signature earlier (RFC 9421 section 2.3).
        $expires = $parameters['expires'] ?? null;
        if ($expires !== null && !(ctype_digit($expires) && $this->clock->now()->getTimestamp() <= (int) $expires)) {
            throw $invalid;
        }
        $base = SignatureBase::build($request, $names[1], $input[1]);
        $signature = base64_decode($signed[1], true);
        if (
            array_diff($required, $names[1]) !== [] || $base === null || $signature === false
            || abs($this->clock->now()->getTimestamp() - $created) > $this->maxAgeSeconds
        ) {
            throw $invalid;
        }
        foreach ($this->keys as $key) {
            if (isset($parameters['keyid']) && $key->keyId?->value !== $parameters['keyid']) {
                continue;
            }
            $algorithm = ZitadelStandardAlgorithms::named($key->algorithm ?? '');
            if ($algorithm === null || !$algorithm->verify($key, $base, $signature) || !self::bound($claims, $key)) {
                continue;
            }
            // The base identifies the message; an ECDSA signature has a second valid form.
            // Both ends of the window count, so the entry lives one second longer than the window.
            if (!$this->replayGuard->first('signature', $base, 2 * $this->maxAgeSeconds + 1)) {
                throw new ZitadelProofRepeatedException('The request was sent before.');
            }

            return [];
        }
        throw $invalid;
    }

    /** A token that names a key (`cnf.jkt`) is good only with a signature of that key. */
    private static function bound(ZitadelClaims $claims, ZitadelPublicKey $key): bool
    {
        $confirmation = $claims->get('cnf');
        if ($confirmation === null) {
            return true;
        }
        $wanted = is_array($confirmation) ? ($confirmation['jkt'] ?? null) : null;

        return is_string($wanted) && $wanted !== '' && hash_equals(ZitadelThumbprint::of($key), $wanted);
    }
}
