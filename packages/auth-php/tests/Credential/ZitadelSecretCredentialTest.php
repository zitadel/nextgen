<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Credential;

use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Credential\ZitadelSecret;
use Zitadel\Auth\Credential\ZitadelSecretCredential;
use Zitadel\Auth\Credential\ZitadelTokenRequest;
use Zitadel\Auth\Identifier\ZitadelClientId;

final class ZitadelSecretCredentialTest extends TestCase
{
    public function testSendsAFormEncodedBasicHeader(): void
    {
        $credential = new ZitadelSecretCredential(new ZitadelClientId('a:b'), new ZitadelSecret('p@ss word'));
        $signed = $credential->authenticate($this->request());

        self::assertSame(['Authorization' => 'Basic ' . base64_encode('a%3Ab:p%40ss+word')], $signed->headers);
        self::assertSame([], $signed->parameters);
    }

    public function testCanSendTheSecretInTheBody(): void
    {
        $credential = new ZitadelSecretCredential(new ZitadelClientId('app'), new ZitadelSecret('s'), true);
        $signed = $credential->authenticate($this->request());

        self::assertSame(['client_id' => 'app', 'client_secret' => 's'], $signed->parameters);
        self::assertSame([], $signed->headers);
    }

    private function request(): ZitadelTokenRequest
    {
        return new ZitadelTokenRequest(new \Uri\Rfc3986\Uri('https://z.example.com/token'));
    }
}
