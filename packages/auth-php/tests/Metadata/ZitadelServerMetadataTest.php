<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Metadata;

use Nyholm\Psr7\Factory\Psr17Factory;
use Nyholm\Psr7\Response;
use PHPUnit\Framework\Attributes\DataProvider;
use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Failure\ZitadelAuthException;
use Zitadel\Auth\Failure\ZitadelIssuerMismatchException;
use Zitadel\Auth\Failure\ZitadelServerRefusedException;
use Zitadel\Auth\Identifier\ZitadelIssuer;
use Zitadel\Auth\Metadata\ZitadelDiscovery;
use Zitadel\Auth\Metadata\ZitadelServerMetadata;
use Zitadel\Auth\Port\ZitadelHttp;
use Zitadel\Auth\Port\ZitadelMemoryCache;
use Zitadel\Auth\Testkit\ZitadelScriptedTransport;
use Zitadel\Auth\Tests\Vectors;

final class ZitadelServerMetadataTest extends TestCase
{
    public function testReadsEndpoints(): void
    {
        $metadata = ZitadelServerMetadata::fromArray(new ZitadelIssuer('https://a.test'), [
            'issuer' => 'https://a.test',
            'token_endpoint' => 'https://a.test/token',
            'authorization_response_iss_parameter_supported' => true,
            'scopes_supported' => ['openid'],
        ]);

        self::assertSame('https://a.test/token', $metadata->endpoint('token_endpoint')->toString());
        self::assertTrue($metadata->has('token_endpoint'));
        self::assertTrue($metadata->sendsIssuerInAnswer());
        self::assertSame(['openid'], $metadata->strings('scopes_supported'));
        $this->expectException(ZitadelServerRefusedException::class);
        $metadata->endpoint('jwks_uri');
    }

    public function testRefusesAnotherIssuer(): void
    {
        $this->expectException(ZitadelIssuerMismatchException::class);

        ZitadelServerMetadata::fromArray(new ZitadelIssuer('https://a.test'), ['issuer' => 'https://a.test/']);
    }

    /** @return iterable<string, array{array<string, mixed>}> */
    public static function shared(): iterable
    {
        return Vectors::cases('metadata');
    }

    /** @param array<string, mixed> $case */
    #[DataProvider('shared')]
    public function testDiscoveryJudgesTheSharedVectors(array $case): void
    {
        $document = json_encode($case['document'], JSON_THROW_ON_ERROR);
        $factory = new Psr17Factory();
        $http = ZitadelHttp::from(new ZitadelScriptedTransport(static fn(): Response => new Response(200, [], $document)), $factory);
        $issuer = new ZitadelIssuer(Vectors::text($case['issuer']));
        $error = null;
        try {
            new ZitadelDiscovery($issuer, $http, new ZitadelMemoryCache())->metadata();
        } catch (ZitadelAuthException $e) {
            $error = $e->errorCode->value;
        }

        self::assertSame($case['error'], $error);
    }
}
