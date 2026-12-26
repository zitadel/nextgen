<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Failure;

use PHPUnit\Framework\Attributes\DataProvider;
use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Failure\ZitadelChallenge;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Internal\Json;
use Zitadel\Auth\Tests\Vectors;

final class ZitadelChallengeTest extends TestCase
{
    public function testWritesQuotedParameters(): void
    {
        $challenge = new ZitadelChallenge('Bearer', ['error' => 'invalid_token', 'realm' => 'a "b" \\c']);

        self::assertSame('Bearer error="invalid_token", realm="a \\"b\\" \\\\c"', $challenge->toHeader());
    }

    public function testReadsBackWhatItWrites(): void
    {
        $challenge = new ZitadelChallenge('DPoP', ['scope' => 'read write', 'realm' => 'a "b", \\c']);
        $read = ZitadelChallenge::fromHeader($challenge->toHeader());

        self::assertNotNull($read);
        self::assertSame('DPoP', $read->scheme);
        self::assertSame($challenge->parameters, $read->parameters);
    }

    public function testReadsUnquotedValuesAndABareScheme(): void
    {
        self::assertSame(['max_age' => '60'], ZitadelChallenge::fromHeader('Bearer max_age=60')?->parameters);
        self::assertSame([], ZitadelChallenge::fromHeader('Bearer')?->parameters);
        self::assertSame('Bearer', new ZitadelChallenge()->toHeader());
    }

    #[DataProvider('unreadable')]
    public function testRefusesAnUnreadableHeader(string $header): void
    {
        self::assertNull(ZitadelChallenge::fromHeader($header));
    }

    /** @return iterable<string, array{string}> */
    public static function unreadable(): iterable
    {
        yield 'empty' => [''];
        yield 'open quote' => ['Bearer error="x'];
        yield 'repeated parameter' => ['Bearer error="a", error="b"'];
        yield 'two challenges' => ['Bearer error="a", DPoP algs="ES256"'];
    }

    public function testRefusesAValueThatWouldSplitTheHeader(): void
    {
        $this->expectException(ZitadelConfigInvalidException::class);

        new ZitadelChallenge('Bearer', ['error' => "a\r\nSet-Cookie: x"]);
    }

    public function testReadsAndBuildsTheHeadersOfEveryLibrary(): void
    {
        $names = ['error' => 'error', 'errorDescription' => 'error_description', 'scope' => 'scope', 'resourceMetadata' => 'resource_metadata', 'acrValues' => 'acr_values', 'maxAgeSeconds' => 'max_age'];
        $parameters = static function (mixed $challenge) use ($names): array {
            $out = [];
            foreach (Json::map($challenge) ?? [] as $name => $value) {
                $out[$names[$name]] = is_array($value) ? implode(' ', Json::strings($value)) : (is_int($value) ? (string) $value : Vectors::text($value));
            }

            return $out;
        };
        foreach (Vectors::cases('challenge', 'build') as [$case]) {
            $built = new ZitadelChallenge(parameters: $parameters($case['challenge']))->toHeader();

            // PHP quotes every value, which RFC 7235 allows for each parameter.
            self::assertEquals(ZitadelChallenge::fromHeader(Vectors::text($case['header'])), ZitadelChallenge::fromHeader($built));
        }
        foreach (Vectors::cases('challenge', 'read') as [$case]) {
            $headers = Json::strings($case['headers']);
            $found = array_find(
                array_map(ZitadelChallenge::fromHeader(...), $headers),
                static fn(?ZitadelChallenge $c): bool => $c !== null && strcasecmp($c->scheme, 'Basic') !== 0,
            );

            self::assertSame($case['found'], $found !== null, $headers[0] ?? '');
            if ($found !== null) {
                self::assertEquals($parameters($case['challenge']), $found->parameters);
            }
        }
    }
}
