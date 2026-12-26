<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Login;

use PHPUnit\Framework\Attributes\DataProvider;
use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Internal\Json;
use Zitadel\Auth\Login\ZitadelReturnTo;
use Zitadel\Auth\Tests\Vectors;

final class ZitadelReturnToTest extends TestCase
{
    #[DataProvider('dangerous')]
    public function testRefusesAnotherSite(string $value): void
    {
        self::assertNull(ZitadelReturnTo::parse($value, new \Uri\Rfc3986\Uri('https://app.example.com/cb')));
    }

    /** @return iterable<array{string}> */
    public static function dangerous(): iterable
    {
        yield ['//evil.com'];
        yield ['/\\evil.com'];
        yield ['\\\\evil.com'];
        yield ['/%5Cevil.com'];
        yield ['/%2Fevil.com'];
        yield ["/\tevil"];
        yield ["/\n/evil.com"];
        yield ['https://evil.com/'];
        yield ['http://app.example.com/'];
        yield ['https://user@app.example.com/'];
        yield ['javascript:alert(1)'];
        yield ['relative'];
        yield [' /a'];
        yield [''];
    }

    public function testKeepsPathAndQueryOfTheSameSite(): void
    {
        $origin = new \Uri\Rfc3986\Uri('https://app.example.com/cb');

        self::assertSame('/a?b=1#c', ZitadelReturnTo::parse('/a?b=1#c', $origin));
        self::assertSame('/a', ZitadelReturnTo::parse('https://app.example.com/a', $origin));
    }

    public function testMatchesTheSharedVectors(): void
    {
        $file = Vectors::file('return_to');
        $origin = new \Uri\Rfc3986\Uri(Vectors::text($file['origin']));
        foreach (Vectors::cases('return_to', 'safe') as [$case]) {
            $result = ZitadelReturnTo::parse(Vectors::text($case['value']), $origin);

            self::assertNotNull($result);
            self::assertSame($case['path'], parse_url($result, PHP_URL_PATH));
        }
        foreach (Json::strings($file['refused']) as $value) {
            self::assertNull(ZitadelReturnTo::parse($value, $origin), $value);
        }
    }
}
