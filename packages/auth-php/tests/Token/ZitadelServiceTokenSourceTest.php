<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Token;

use Zitadel\Auth\Tests\AuthTestCase;

final class ZitadelServiceTokenSourceTest extends AuthTestCase
{
    public function testReusesTheTokenUntilShortlyBeforeItExpires(): void
    {
        $this->issuer->answer('/token', ['access_token' => 'one', 'token_type' => 'Bearer', 'expires_in' => 100]);
        $source = $this->auth()->serviceTokens();
        self::assertSame('one', $source->token()->reveal());
        $this->issuer->answer('/token', ['access_token' => 'two', 'token_type' => 'Bearer', 'expires_in' => 100]);
        $this->clock->advance(69);
        self::assertSame('one', $source->token()->reveal());
        $this->clock->advance(1);
        self::assertSame('two', $source->token()->reveal());
    }

    public function testSharesASealedTokenThroughTheCache(): void
    {
        $this->issuer->answer('/token', ['access_token' => 'shared-token', 'token_type' => 'Bearer', 'expires_in' => 300]);

        self::assertSame('shared-token', $this->auth()->serviceTokens()->token()->reveal());
        $this->issuer->answer('/token', [], 500);
        self::assertSame('shared-token', $this->auth()->serviceTokens()->token()->reveal());
    }
}
