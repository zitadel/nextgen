<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Jose;

use PHPUnit\Framework\Attributes\DataProvider;
use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Failure\ZitadelTokenInvalidException;
use Zitadel\Auth\Jose\ZitadelPemDecrypter;

final class ZitadelPemDecrypterTest extends TestCase
{
    #[DataProvider('vectors')]
    public function testMatchesTheSharedVector(string $pem, string $token, ?string $plaintext): void
    {
        if ($plaintext === null) {
            $this->expectException(ZitadelTokenInvalidException::class);
        }

        self::assertSame($plaintext, ZitadelPemDecrypter::fromPem($pem)->decrypt($token));
    }

    /** @return iterable<string, array{string, string, ?string}> */
    public static function vectors(): iterable
    {
        $file = json_decode((string) file_get_contents(__DIR__ . '/../../../auth-testdata/vectors/jwe.json'), true, flags: JSON_THROW_ON_ERROR);
        \assert(is_array($file) && is_array($file['cases']));
        foreach ($file['cases'] as $case) {
            \assert(is_array($case));
            $pem = $file[($case['key'] ?? null) === 'ec' ? 'ecPrivateKeyPem' : 'privateKeyPem'];
            $plaintext = $case['plaintext'] ?? null;
            \assert(is_string($case['name']) && is_string($pem) && is_string($case['token']));
            \assert($plaintext === null || is_string($plaintext));

            yield $case['name'] => [$pem, $case['token'], $plaintext];
        }
    }

    public function testRefusesAKeyThatCannotBeRead(): void
    {
        $this->expectException(ZitadelConfigInvalidException::class);

        ZitadelPemDecrypter::fromPem('not a key');
    }

    public function testRefusesAFileThatIsMissing(): void
    {
        $this->expectException(ZitadelConfigInvalidException::class);

        ZitadelPemDecrypter::fromFile(__DIR__ . '/missing.pem');
    }
}
