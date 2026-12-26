<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Credential;

use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Credential\ZitadelPublicCredential;
use Zitadel\Auth\Credential\ZitadelTokenRequest;
use Zitadel\Auth\Identifier\ZitadelClientId;

final class ZitadelPublicCredentialTest extends TestCase
{
    public function testSendsOnlyTheClientId(): void
    {
        $request = new ZitadelTokenRequest(new \Uri\Rfc3986\Uri('https://z.example.com/token'));
        $signed = new ZitadelPublicCredential(new ZitadelClientId('app'))->authenticate($request);

        self::assertSame(['client_id' => 'app'], $signed->parameters);
        self::assertSame([], $signed->headers);
    }
}
