<?php

declare(strict_types=1);

namespace Zitadel\Auth\Credential;

use Psr\Clock\ClockInterface;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Identifier\ZitadelClientId;
use Zitadel\Auth\Identifier\ZitadelIssuer;
use Zitadel\Auth\Internal\Base64Url;
use Zitadel\Auth\Internal\SystemClock;
use Zitadel\Auth\Jose\ZitadelJwt;
use Zitadel\Auth\Jose\ZitadelSignerInterface;

/**
 * Proves the application with a signed key, `private_key_jwt` of RFC 7523.
 *
 * As the `credential` option only the signer is needed. `ZitadelAuth` adds the rest.
 */
final readonly class ZitadelSignedCredential implements ZitadelCredentialInterface
{
    private const string TYPE = 'urn:ietf:params:oauth:client-assertion-type:jwt-bearer';

    public function __construct(
        private ZitadelSignerInterface $signer,
        public ?ZitadelClientId $clientId = null,
        private ?ZitadelIssuer $audience = null,
        private ClockInterface $clock = new SystemClock(),
    ) {}

    /**
     * The same credential for the client and the server of an application.
     *
     * @internal
     */
    #[\NoDiscard]
    public function bound(ZitadelClientId $clientId, ZitadelIssuer $audience, ClockInterface $clock): self
    {
        return new self($this->signer, $this->clientId ?? $clientId, $this->audience ?? $audience, $clock);
    }

    #[\Override]
    public function authenticate(ZitadelTokenRequest $request): ZitadelTokenRequest
    {
        if ($this->clientId === null || $this->audience === null) {
            throw new ZitadelConfigInvalidException('credential', 'needs a client ID and an issuer');
        }
        $now = $this->clock->now()->getTimestamp();
        $assertion = ZitadelJwt::sign($this->signer, [
            'iss' => $this->clientId->value,
            'sub' => $this->clientId->value,
            'aud' => $this->audience->value,
            'jti' => Base64Url::encode(random_bytes(16)),
            'iat' => $now,
            'exp' => $now + 60,
        ]);

        return $request
            ->withParameter('client_id', $this->clientId->value)
            ->withParameter('client_assertion_type', self::TYPE)
            ->withParameter('client_assertion', $assertion);
    }
}
