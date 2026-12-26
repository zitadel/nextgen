<?php

declare(strict_types=1);

namespace Zitadel\Auth\Jose;

use Zitadel\Auth\Internal\Base64Url;
use Zitadel\Auth\Internal\Json;

/**
 * The JWK thumbprint with SHA-256 (RFC 7638).
 */
final class ZitadelThumbprint
{
    private const array MEMBERS = ['RSA' => ['e', 'kty', 'n'], 'EC' => ['crv', 'kty', 'x', 'y'], 'OKP' => ['crv', 'kty', 'x']];

    public static function of(ZitadelPublicKey $key): string
    {
        $jwk = $key->toJwk();
        $members = [];
        foreach (self::MEMBERS[$jwk['kty']] ?? [] as $name) {
            $members[$name] = $jwk[$name];
        }

        return Base64Url::encode(hash('sha256', Json::encode($members), true));
    }
}
