<?php

declare(strict_types=1);

namespace Zitadel\Auth\Grant;

use Psr\Clock\ClockInterface;
use Zitadel\Auth\Identifier\ZitadelIssuer;
use Zitadel\Auth\Identifier\ZitadelScope;
use Zitadel\Auth\Identifier\ZitadelUserId;
use Zitadel\Auth\Internal\Base64Url;
use Zitadel\Auth\Internal\Grants;
use Zitadel\Auth\Jose\ZitadelJwt;
use Zitadel\Auth\Jose\ZitadelSignerInterface;

/**
 * A token for a signed assertion (RFC 7523 section 2.1). ZITADEL calls it the JWT profile. A new
 * assertion is signed for every request.
 */
final readonly class ZitadelAssertionGrant implements ZitadelGrantInterface
{
    /** @param list<ZitadelScope> $scopes */
    public function __construct(
        private ZitadelSignerInterface $signer,
        private ZitadelUserId $subject,
        private ZitadelIssuer $audience,
        private ClockInterface $clock,
        private array $scopes = [],
    ) {}

    #[\Override]
    public function parameters(): array
    {
        $now = $this->clock->now()->getTimestamp();

        return [
            'grant_type' => 'urn:ietf:params:oauth:grant-type:jwt-bearer',
            'assertion' => ZitadelJwt::sign($this->signer, [
                'iss' => $this->subject->value,
                'sub' => $this->subject->value,
                'aud' => $this->audience->value,
                'jti' => Base64Url::encode(random_bytes(16)),
                'iat' => $now,
                'exp' => $now + 60,
            ]),
            ...Grants::optional($this->scopes, null),
        ];
    }
}
