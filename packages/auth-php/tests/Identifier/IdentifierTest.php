<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Identifier;

use PHPUnit\Framework\Attributes\DataProvider;
use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Identifier\ZitadelAudience;
use Zitadel\Auth\Identifier\ZitadelClientId;
use Zitadel\Auth\Identifier\ZitadelIdpId;
use Zitadel\Auth\Identifier\ZitadelIssuer;
use Zitadel\Auth\Identifier\ZitadelKeyId;
use Zitadel\Auth\Identifier\ZitadelProjectId;
use Zitadel\Auth\Identifier\ZitadelResourceUrl;
use Zitadel\Auth\Identifier\ZitadelRole;
use Zitadel\Auth\Identifier\ZitadelScope;
use Zitadel\Auth\Identifier\ZitadelServerSessionId;
use Zitadel\Auth\Identifier\ZitadelSessionId;
use Zitadel\Auth\Identifier\ZitadelTeamId;
use Zitadel\Auth\Identifier\ZitadelUserId;

final class IdentifierTest extends TestCase
{
    private const array ADDRESSES = [
        'https://acme.zitadel.cloud', 'https://ACME.zitadel.cloud/', 'http://localhost:8080',
        'http://127.0.0.1', 'http://[::1]:9000/path', 'https://a.example/@x',
    ];

    private const array BAD_ADDRESSES = ['not a url', '/relative', 'ftp://example.com', 'http://example.com', 'https://example.com/#x', '', 'https://user:s3cret@a.example', 'https://user@a.example/x', 'https://@a.example', ' https://a.example', 'acme.zitadel.cloud'];

    #[DataProvider('addresses')]
    public function testResourceUrlAudienceKeepsText(string $class, string $how, string $address): void
    {
        if ($how === 'audience') {
            self::assertSame($address, ZitadelAudience::fromResourceUrl(new ZitadelResourceUrl($address))->value);
        } elseif ($how === 'text') {
            $built = new $class($address);
            self::assertInstanceOf(\Stringable::class, $built);
            self::assertSame($address, (string) $built);
        } elseif ($how === 'uri') {
            $uri = new \Uri\Rfc3986\Uri($address);
            $built = new $class($uri);
            self::assertInstanceOf(\Stringable::class, $built);
            self::assertSame($uri->toRawString(), (string) $built);
        } else {
            self::assertRefused(static fn(): object => new $class($address));
        }
    }

    /** @return iterable<string, array{class-string, string, string}> */
    public static function addresses(): iterable
    {
        yield 'keeps the slash as an audience' => [ZitadelResourceUrl::class, 'audience', 'https://API.example.com/x/'];
        foreach (['resource' => ZitadelResourceUrl::class, 'issuer' => ZitadelIssuer::class] as $kind => $class) {
            foreach (self::ADDRESSES as $address) {
                yield "$kind keeps the text of $address" => [$class, 'text', $address];
                yield "$kind keeps the URI $address" => [$class, 'uri', $address];
            }
            $bad = $class === ZitadelIssuer::class ? [...self::BAD_ADDRESSES, 'https://example.com/?a=1'] : self::BAD_ADDRESSES;
            foreach ($bad as $address) {
                yield "$kind refuses $address" => [$class, 'refused', $address];
            }
        }
    }

    #[DataProvider('identifiers')]
    public function testStringsAndFromRoundTrip(string $class, string $how, string $text): void
    {
        if ($how === 'refused') {
            self::assertRefused(static fn(): object => new $class($text));

            return;
        }
        $built = new $class($text);
        self::assertInstanceOf(\Stringable::class, $built);

        self::assertSame([$text, $text], [(string) $built, array_column([$built], 'value')[0] ?? null]);
    }

    /** @return iterable<string, array{class-string, string, string}> */
    public static function identifiers(): iterable
    {
        foreach ([ZitadelAudience::class, ZitadelClientId::class, ZitadelIdpId::class, ZitadelKeyId::class, ZitadelProjectId::class, ZitadelRole::class, ZitadelScope::class, ZitadelServerSessionId::class, ZitadelSessionId::class, ZitadelTeamId::class, ZitadelUserId::class] as $class) {
            $name = substr((string) strrchr($class, '\\'), 8);
            yield "$name keeps a long value" => [$class, 'kept', 'abc-1'];
            yield "$name keeps a short value" => [$class, 'kept', 'b'];
            yield "$name refuses an empty value" => [$class, 'refused', ''];
        }
        yield 'a scope refuses a space' => [ZitadelScope::class, 'refused', 'read write'];
    }

    public function testWritesBackTheScopesThatItRead(): void
    {
        $scopes = array_map(static fn(string $one): ZitadelScope => new ZitadelScope($one), ['a', 'b']);

        self::assertSame(['a', 'b'], array_map(static fn(ZitadelScope $scope): string => (string) $scope, $scopes));
    }

    public function testKeepsTheText(): void
    {
        foreach ([ZitadelAudience::class, ZitadelClientId::class, ZitadelKeyId::class, ZitadelProjectId::class, ZitadelRole::class, ZitadelScope::class, ZitadelServerSessionId::class, ZitadelSessionId::class, ZitadelTeamId::class, ZitadelUserId::class] as $class) {
            self::assertSame('abc/', (string) new $class('abc/'));
        }
        self::assertSame('123', (string) new ZitadelIdpId('123'));
    }

    public function testRefusesAnInvalidValue(): void
    {
        foreach ([ZitadelAudience::class, ZitadelClientId::class, ZitadelIdpId::class, ZitadelKeyId::class, ZitadelProjectId::class, ZitadelRole::class, ZitadelScope::class, ZitadelServerSessionId::class, ZitadelSessionId::class, ZitadelTeamId::class, ZitadelUserId::class] as $class) {
            self::assertRefused(static fn(): object => new $class(''));
        }
        self::assertRefused(static fn(): object => new ZitadelScope('a b'));
    }

    public function testKeepsAnAtSignInThePath(): void
    {
        self::assertSame('https://a.example/@x', (string) new ZitadelIssuer('https://a.example/@x'));
        self::assertSame('https://a.example/@x', (string) new ZitadelResourceUrl('https://a.example/@x'));
    }

    private static function assertRefused(\Closure $build): void
    {
        try {
            $build();
            self::fail('The value was accepted.');
        } catch (ZitadelConfigInvalidException $error) {
            self::assertNotSame('', $error->field);
        }
    }
}
