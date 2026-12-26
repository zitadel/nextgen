<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Proof;

use Nyholm\Psr7\ServerRequest;
use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Credential\ZitadelAccessToken;
use Zitadel\Auth\Credential\ZitadelSecret;
use Zitadel\Auth\Jose\ZitadelPemSigner;
use Zitadel\Auth\Proof\ZitadelHttpSignatureSender;
use Zitadel\Auth\Testkit\ZitadelFixedClock;

final class ZitadelHttpSignatureSenderTest extends TestCase
{
    public function testCoversTheTokenAndTheBody(): void
    {
        $key = openssl_pkey_new(['private_key_type' => OPENSSL_KEYTYPE_EC, 'curve_name' => 'prime256v1']);
        self::assertNotFalse($key);
        openssl_pkey_export($key, $pem);
        self::assertIsString($pem);
        $sender = new ZitadelHttpSignatureSender(new ZitadelPemSigner(new ZitadelSecret($pem), 'ES256'), 'agent', new ZitadelFixedClock());

        $signed = $sender->prove(new ServerRequest('POST', 'https://api.test/a?b=1', [], 'data'), new ZitadelAccessToken('t'), 'n');

        self::assertStringContainsString('"authorization" "content-digest");created=', $signed->getHeaderLine('Signature-Input'));
        self::assertStringEndsWith(';alg="ecdsa-p256-sha256";nonce="n";tag="agent"', $signed->getHeaderLine('Signature-Input'));
    }
}
