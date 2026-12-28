<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Credential;

use PHPUnit\Framework\Attributes\DataProvider;
use PHPUnit\Framework\Attributes\TestWith;
use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Credential\ZitadelSealer;
use Zitadel\Auth\Credential\ZitadelSecret;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Failure\ZitadelTokenInvalidException;
use Zitadel\Auth\Tests\RecordsVectors;
use Zitadel\Auth\Tests\Vectors;

final class SealerTest extends TestCase
{
    use RecordsVectors;

    #[DataProvider('sealed')]
    public function testSealerRotationAndPurpose(string $case): void
    {
        $old = new ZitadelSecret(str_repeat('a', 32));
        $new = new ZitadelSecret(str_repeat('b', 32));
        $sealed = new ZitadelSealer([$old])->seal('session', 'data');
        $rotated = new ZitadelSealer([$new, $old]);
        $middle = intdiv(strlen($sealed), 2);
        $tampered = substr_replace($sealed, $sealed[$middle] === 'A' ? 'B' : 'A', $middle, 1);
        if ($case === 'an old secret still opens') {
            self::assertSame('data', $rotated->open('session', $sealed));

            return;
        }
        if ($case === 'each seal differs') {
            self::assertNotSame($sealed, new ZitadelSealer([$old])->seal('session', 'data'));

            return;
        }
        [$sealer, $purpose, $value] = match ($case) {
            'another purpose' => [$rotated, 'attempt', $sealed],
            'a dropped secret' => [new ZitadelSealer([$new]), 'session', $sealed],
            'a changed middle' => [$rotated, 'session', $tampered],
            'a changed end' => [$rotated, 'session', substr($sealed, 0, -2) . 'xx'],
            'an empty value' => [$rotated, 'session', ''],
            'not base64' => [$rotated, 'session', '!!'],
            'too short' => [$rotated, 'session', 'AQ'],
            default => self::fail('No such case: ' . $case),
        };

        $this->expectException(ZitadelTokenInvalidException::class);
        $sealer->open($purpose, $value);
    }

    /** @return iterable<string, array{string}> */
    public static function sealed(): iterable
    {
        foreach (['an old secret still opens', 'each seal differs', 'another purpose', 'a dropped secret', 'a changed middle', 'a changed end', 'an empty value', 'not base64', 'too short'] as $case) {
            yield $case => [$case];
        }
    }

    /** @param list<string> $secrets */
    #[TestWith([[]], 'none')]
    #[TestWith([['short']], 'a short one')]
    public function testSealerNeedsLongSecrets(array $secrets): void
    {
        try {
            new ZitadelSealer(array_map(static fn(string $secret): ZitadelSecret => new ZitadelSecret($secret), $secrets));
            self::fail('The secrets were accepted.');
        } catch (ZitadelConfigInvalidException $error) {
            self::assertSame('secrets', $error->field);
        }
    }

    #[DataProvider('cookies')]
    public function testOpenSharedVectors(string $secret, string $purpose, string $sealed, mixed $plaintext): void
    {
        self::assertSame($plaintext, new ZitadelSealer([new ZitadelSecret($secret)])->open($purpose, $sealed));
    }

    /** @return iterable<string, array{string, string, string, mixed}> */
    public static function cookies(): iterable
    {
        $secret = Vectors::text(Vectors::file('cookie')['secret']);
        foreach (Vectors::cases('cookie') as $name => [$case]) {
            yield $name => [$secret, Vectors::text($case['purpose']), Vectors::text($case['sealed']), $case['plaintext']];
        }
    }
}
