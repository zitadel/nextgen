<?php

declare(strict_types=1);

namespace Zitadel\Auth\Proof;

use Psr\Clock\ClockInterface;
use Psr\Http\Message\RequestInterface;
use Zitadel\Auth\Credential\ZitadelAccessToken;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Failure\ZitadelProofInvalidException;
use Zitadel\Auth\Internal\Base64Url;
use Zitadel\Auth\Internal\Dpop;
use Zitadel\Auth\Internal\Json;
use Zitadel\Auth\Internal\SystemClock;
use Zitadel\Auth\Jose\ZitadelSignerInterface;
use Zitadel\Auth\Jose\ZitadelThumbprint;

/**
 * Signs a DPoP proof for each request (RFC 9449). The tokens are bound to its key.
 */
final readonly class ZitadelDPoPSender implements ZitadelProofSenderInterface
{
    /** The JWS name of the signature of the proofs. */
    public string $algorithm;

    /** The fingerprint of the key, which bound tokens carry as `cnf.jkt`. */
    public string $thumbprint;

    /** @var array<string, string> */
    private array $jwk;

    /**
     * @param ZitadelSignerInterface $signer a key for ES256 or EdDSA
     */
    public function __construct(private ZitadelSignerInterface $signer, private ClockInterface $clock = new SystemClock())
    {
        $key = $signer->publicKey();
        $kind = ['ES256' => 'P-256', 'EdDSA' => 'Ed25519'];
        $this->algorithm = $key->algorithm ?? '';
        $jwk = $this->algorithm === 'ES256' || $this->algorithm === 'EdDSA' ? $key->toJwk() : [];
        if (($jwk['crv'] ?? null) !== ($kind[$this->algorithm] ?? '')) {
            throw new ZitadelConfigInvalidException('dpop', 'needs a key for ES256 or EdDSA');
        }
        unset($jwk['alg'], $jwk['kid']);
        $this->jwk = $jwk;
        $this->thumbprint = ZitadelThumbprint::of($key);
    }

    /**
     * Returns the request with a `DPoP` header, and with a token also the `Authorization` header
     * of the `DPoP` scheme. Token, introspection and revocation requests pass no token.
     */
    #[\Override]
    public function prove(
        RequestInterface $request,
        #[\SensitiveParameter]
        ?ZitadelAccessToken $token,
        ?string $nonce = null,
    ): RequestInterface {
        $uri = $request->getUri();
        $authority = $request->hasHeader('Host') ? $request->getHeaderLine('Host') : $uri->getAuthority();
        $claims = [
            'htm' => $request->getMethod(),
            'htu' => Dpop::target($uri->getScheme() . '://' . $authority . $uri->getPath())
                ?? throw new ZitadelProofInvalidException('The request has no absolute address.', standard: Dpop::STANDARD),
            'iat' => $this->clock->now()->getTimestamp(),
            'jti' => Base64Url::encode(random_bytes(16)),
        ];
        if ($nonce !== null && $nonce !== '') {
            $claims['nonce'] = $nonce;
        }
        if ($token !== null) {
            $claims['ath'] = Dpop::hash($token->reveal());
            $request = $request->withHeader('Authorization', 'DPoP ' . $token->reveal());
        }
        $header = ['typ' => Dpop::TYPE, 'alg' => $this->algorithm, 'jwk' => $this->jwk];
        $signed = Base64Url::encode(Json::encode($header)) . '.' . Base64Url::encode(Json::encode($claims));

        return $request->withHeader(Dpop::HEADER, $signed . '.' . Base64Url::encode($this->signer->sign($signed)));
    }
}
