<?php

declare(strict_types=1);

namespace Zitadel\Auth\Proof;

use Psr\Clock\ClockInterface;
use Psr\Http\Message\RequestInterface;
use Zitadel\Auth\Credential\ZitadelAccessToken;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Failure\ZitadelProofInvalidException;
use Zitadel\Auth\Internal\SignatureBase;
use Zitadel\Auth\Internal\SystemClock;
use Zitadel\Auth\Jose\ZitadelSignerInterface;

/**
 * Signs a request with an HTTP message signature (RFC 9421) over the method, the address, the
 * token and the digest of the body (RFC 9530).
 */
final readonly class ZitadelHttpSignatureSender implements ZitadelProofSenderInterface
{
    private string $algorithm;

    /**
     * @param string $tag names the purpose of the signatures
     */
    public function __construct(
        private ZitadelSignerInterface $signer,
        private string $tag,
        private ClockInterface $clock = new SystemClock(),
    ) {
        $this->algorithm = SignatureBase::algorithm($signer->publicKey()->algorithm)
            ?? throw new ZitadelConfigInvalidException('signer', 'has an algorithm that RFC 9421 does not name');
        if (preg_match('/^[\x20-\x7E]*$/D', $tag . ($signer->publicKey()->keyId->value ?? '')) !== 1) {
            throw new ZitadelConfigInvalidException('tag', 'has characters that cannot go into a header');
        }
    }

    #[\Override]
    public function prove(
        RequestInterface $request,
        #[\SensitiveParameter]
        ?ZitadelAccessToken $token,
        ?string $nonce = null,
    ): RequestInterface {
        $body = SignatureBase::body($request)
            ?? throw new ZitadelProofInvalidException('The body cannot be signed.');
        $names = ['@method', '@authority', '@path', '@query'];
        if ($token !== null) {
            $request = $request->withHeader('Authorization', 'Bearer ' . $token->reveal());
            $names[] = 'authorization';
        }
        if ($body !== '') {
            $request = $request->withHeader('Content-Digest', SignatureBase::digest($body));
            $names[] = 'content-digest';
        }
        $quote = static fn(string $v): string => '"' . addcslashes($v, '"\\') . '"';
        $parameters = '(' . implode(' ', array_map($quote, $names)) . ');created=' . $this->clock->now()->getTimestamp();
        $keyId = $this->signer->publicKey()->keyId;
        $parameters .= $keyId === null ? '' : ';keyid=' . $quote($keyId->value);
        $parameters .= ';alg=' . $quote($this->algorithm);
        $parameters .= $nonce === null ? '' : ';nonce=' . $quote($nonce);
        $parameters .= $this->tag === '' ? '' : ';tag=' . $quote($this->tag);
        $base = SignatureBase::build($request, $names, $parameters)
            ?? throw new ZitadelProofInvalidException('The request cannot be signed.');

        return $request
            ->withHeader('Signature-Input', 'sig1=' . $parameters)
            ->withHeader('Signature', 'sig1=:' . base64_encode($this->signer->sign($base)) . ':');
    }
}
