<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Credential;

use PHPUnit\Framework\Attributes\DataProvider;
use PHPUnit\Framework\Attributes\TestWith;
use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Credential\ZitadelAccessToken;
use Zitadel\Auth\Credential\ZitadelIdToken;
use Zitadel\Auth\Credential\ZitadelRefreshToken;
use Zitadel\Auth\Credential\ZitadelSecret;
use Zitadel\Auth\Credential\ZitadelTokenRequest;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;

final class TokenTest extends TestCase
{
    #[DataProvider('printed')]
    public function testHidesTheValueOfEachTypeOnEveryPath(string $class, string $way): void
    {
        if ($class === ZitadelTokenRequest::class) {
            $request = new ZitadelTokenRequest(new \Uri\Rfc3986\Uri('https://z.example.com/token'), ['code' => 'zzz-code']);
            self::assertStringNotContainsString('zzz-code', print_r($request, true));

            return;
        }
        $value = match ($class) {
            ZitadelAccessToken::class => new ZitadelAccessToken('abc123'),
            ZitadelSecret::class => new ZitadelSecret('abc123'),
            ZitadelRefreshToken::class => new ZitadelRefreshToken('abc123'),
            ZitadelIdToken::class => new ZitadelIdToken('abc123'),
            default => self::fail('No such class: ' . $class),
        };
        if ($way === 'reveal') {
            self::assertSame('abc123', $value->reveal());

            return;
        }
        if ($way === 'text') {
            self::assertSame('[redacted]', (string) $value);

            return;
        }
        if ($way === 'var_dump') {
            ob_start();
            var_dump($value);
            $out = (string) ob_get_clean();
        } else {
            $out = match ($way) {
                'json_encode' => (string) json_encode([$value, (object) ['t' => $value]]),
                'print_r' => print_r($value, true),
                'print_r of a list' => print_r([$value], true),
                'var_export' => var_export($value, true),
                'var_export of an array' => var_export((array) $value, true),
                default => self::fail('No such way: ' . $way),
            };
        }

        self::assertStringNotContainsString('abc123', $out);
        self::assertStringNotContainsString(bin2hex('abc123'), $out);
    }

    /** @return iterable<string, array{class-string, string}> */
    public static function printed(): iterable
    {
        foreach ([ZitadelAccessToken::class, ZitadelSecret::class, ZitadelRefreshToken::class, ZitadelIdToken::class] as $class) {
            foreach (['text', 'json_encode', 'print_r', 'print_r of a list', 'var_export', 'var_export of an array', 'var_dump', 'reveal'] as $way) {
                yield substr((string) strrchr($class, '\\'), 1) . ' by ' . $way => [$class, $way];
            }
        }
        yield 'a token request by print_r' => [ZitadelTokenRequest::class, 'print_r'];
    }

    #[TestWith([ZitadelAccessToken::class], 'AccessToken')]
    #[TestWith([ZitadelSecret::class], 'Secret')]
    #[TestWith([ZitadelRefreshToken::class], 'RefreshToken')]
    #[TestWith([ZitadelIdToken::class], 'IdToken')]
    public function testRefusesAnEmptyValue(string $class): void
    {
        $this->expectException(ZitadelConfigInvalidException::class);
        new $class('');
    }

    #[TestWith([ZitadelAccessToken::class])]
    #[TestWith([ZitadelRefreshToken::class])]
    #[TestWith([ZitadelIdToken::class])]
    public function testRefusesEmptyTokens(string $class): void
    {
        $this->expectException(ZitadelConfigInvalidException::class);
        new $class('');
    }
}
