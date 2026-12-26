<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Internal;

use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Internal\Der;

final class DerTest extends TestCase
{
    public function testWritesIntegersAsPositiveNumbers(): void
    {
        self::assertSame("\x02\x02\x00\x80", Der::integer("\x80"));
        self::assertSame("\x02\x01\x05", Der::integer("\x00\x05"));
        self::assertSame("\x30\x81\x80" . str_repeat('a', 128), Der::sequence(str_repeat('a', 128)));
    }

    public function testBuildsAnRsaKeyThatOpensslReads(): void
    {
        $private = openssl_pkey_new(['private_key_type' => OPENSSL_KEYTYPE_RSA, 'private_key_bits' => 2048]);
        self::assertNotFalse($private);
        $details = openssl_pkey_get_details($private);
        self::assertIsArray($details);
        $rsa = $details['rsa'] ?? null;
        self::assertIsArray($rsa);
        self::assertIsString($rsa['n']);
        self::assertIsString($rsa['e']);

        self::assertSame($details['key'], Der::rsaPublicKey($rsa['n'], $rsa['e']));
    }
}
