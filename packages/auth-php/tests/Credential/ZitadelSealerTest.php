<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Credential;

use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Credential\ZitadelSealer;
use Zitadel\Auth\Credential\ZitadelSecret;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Failure\ZitadelTokenInvalidException;
use Zitadel\Auth\Internal\Json;

final class ZitadelSealerTest extends TestCase
{
    public function testOpensWithEverySecretButOnlyForTheSamePurpose(): void
    {
        $old = new ZitadelSecret(str_repeat('a', 32));
        $new = new ZitadelSecret(str_repeat('b', 32));
        $sealed = new ZitadelSealer([$old])->seal('session', 'data');
        $rotated = new ZitadelSealer([$new, $old]);

        self::assertSame('data', $rotated->open('session', $sealed));
        self::assertNotSame($sealed, new ZitadelSealer([$old])->seal('session', 'data'));
        foreach ([['attempt', $sealed], ['session', substr($sealed, 0, -2) . 'xx'], ['session', '']] as [$purpose, $value]) {
            try {
                $rotated->open($purpose, $value);
                self::fail('The value was opened.');
            } catch (ZitadelTokenInvalidException) {
            }
        }
    }

    public function testOpensTheValuesOfEveryZitadelLibrary(): void
    {
        $json = file_get_contents(__DIR__ . '/../../../auth-testdata/vectors/cookie.json');
        self::assertIsString($json);
        $vector = Json::object($json);
        self::assertIsString($vector['secret'] ?? null);
        self::assertIsArray($vector['cases'] ?? null);
        $sealer = new ZitadelSealer([new ZitadelSecret($vector['secret'])]);
        foreach ($vector['cases'] as $case) {
            self::assertIsArray($case);
            self::assertIsString($case['purpose']);
            self::assertIsString($case['sealed']);
            self::assertSame($case['plaintext'], $sealer->open($case['purpose'], $case['sealed']));
        }
    }

    public function testRefusesAShortSecret(): void
    {
        $this->expectException(ZitadelConfigInvalidException::class);

        new ZitadelSealer([new ZitadelSecret('short')]);
    }
}
