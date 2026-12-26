<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Jose;

use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Internal\Json;
use Zitadel\Auth\Jose\ZitadelPublicKey;
use Zitadel\Auth\Jose\ZitadelThumbprint;
use Zitadel\Auth\Tests\Vectors;

final class ZitadelThumbprintTest extends TestCase
{
    public function testMatchesTheExampleOfRfc8037(): void
    {
        $key = ZitadelPublicKey::fromJwk(['kty' => 'OKP', 'crv' => 'Ed25519', 'x' => '11qYAYKxCrfVS_7TyWQHOg7hcvPapiMlrwIaaPcHURo']);

        self::assertSame('kPrK_qmxVWaYVA9wwBF6Iuo3vVzz7TxHCTwXBygrS4k', ZitadelThumbprint::of($key));
    }

    public function testMatchesTheSharedVectors(): void
    {
        foreach (Vectors::cases('thumbprint') as [$case]) {
            $jwk = Json::map($case['jwk']) ?? [];

            self::assertSame($case['thumbprint'], ZitadelThumbprint::of(ZitadelPublicKey::fromJwk($jwk)));
        }
    }
}
