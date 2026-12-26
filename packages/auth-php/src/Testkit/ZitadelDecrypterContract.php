<?php

declare(strict_types=1);

namespace Zitadel\Auth\Testkit;

use PHPUnit\Framework\Attributes\TestWith;
use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Failure\ZitadelTokenInvalidException;
use Zitadel\Auth\Jose\ZitadelDecrypterInterface;

/**
 * The rules of a decrypter.
 *
 * Extend this class and return your implementation, a token for its key and the content of the token.
 */
abstract class ZitadelDecrypterContract extends TestCase
{
    abstract protected function createDecrypter(): ZitadelDecrypterInterface;

    abstract protected function token(): string;

    abstract protected function plaintext(): string;

    public function testOpensATokenForItsKey(): void
    {
        self::assertSame($this->plaintext(), $this->createDecrypter()->decrypt($this->token()));
    }

    public function testRefusesAChangedToken(): void
    {
        $token = $this->token();
        $at = (int) strrpos($token, '.') + 3;
        $token[$at] = $token[$at] === 'A' ? 'B' : 'A';
        $this->expectException(ZitadelTokenInvalidException::class);

        $this->createDecrypter()->decrypt($token);
    }

    #[TestWith(['a.b.c.d.e'])]
    #[TestWith([''])]
    public function testRefusesWhatIsNotEncrypted(string $token): void
    {
        $this->expectException(ZitadelTokenInvalidException::class);

        $this->createDecrypter()->decrypt($token);
    }
}
