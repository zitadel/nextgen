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

/**
 * Checks an HTTP message signature. It must cover the method, the address, the token and, when
 * there is a body, its digest.
 */
final readonly class ZitadelHttpSignatureChecker implements ZitadelProofCheckerInterface
{
    private int $maxAgeSeconds;

    /**
     * @param list<ZitadelPublicKey> $keys the keys of the accepted senders
     * @param ZitadelReplayGuard|null $replayGuard refuses a signature that was used before
     */
    public function __construct(
        private array $keys,
        private ClockInterface $clock,
        ?\DateInterval $maxAge = null,
        private ?ZitadelReplayGuard $replayGuard = null,
    ) {
        if ($keys === []) {
            throw new ZitadelConfigInvalidException('keys', 'must not be empty');
        }
        $this->maxAgeSeconds = $maxAge === null ? 60 : new \DateTimeImmutable('@0')->add($maxAge)->getTimestamp();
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
        preg_match_all('/;([a-z]+)=(?:"([^"]*)"|(\d+))/', $input[3], $matches, PREG_SET_ORDER);
        $parameters = [];
        foreach ($matches as $match) {
            $parameters[$match[1]] = $match[3] ?? $match[2] ?? '';
        }
        $body = SignatureBase::body($request) ?? throw $invalid;
        $required = ['@method', '@authority', '@path', '@query'];
        if ($request->hasHeader('Authorization')) {
            $required[] = 'authorization';
        }
        if ($body !== '') {
            $required[] = 'content-digest';
            if (!hash_equals(SignatureBase::digest($body), $request->getHeaderLine('Content-Digest'))) {
                throw $invalid;
            }
        }
        $created = (int) ($parameters['created'] ?? 0);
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
            if ($algorithm === null || !$algorithm->verify($key, $base, $signature)) {
                continue;
            }
            // The base identifies the message; an ECDSA signature has a second valid form.
            if ($this->replayGuard?->first('signature', $base, 2 * $this->maxAgeSeconds) === false) {
                throw new ZitadelProofRepeatedException('The request was sent before.');
            }

            return [];
        }
        throw $invalid;
    }
}
