<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Resource;

use PHPUnit\Framework\Attributes\DataProvider;
use Zitadel\Auth\Guard\ZitadelProceed;
use Zitadel\Auth\Guard\ZitadelRefuse;
use Zitadel\Auth\Identifier\ZitadelResourceUrl;
use Zitadel\Auth\Identifier\ZitadelScope;
use Zitadel\Auth\Tests\AuthTestCase;

final class ZitadelProtectedResourceTest extends AuthTestCase
{
    private const string API = 'https://api.example.com/v1';

    public function testLetsAUserWithTheScopePass(): void
    {
        $result = $this->resource()->decide($this->request()->withHeader('Authorization', 'Bearer ' . $this->jwt([])));

        self::assertInstanceOf(ZitadelProceed::class, $result);
        self::assertSame('u', $result->principal?->id->value);
        self::assertSame('https://api.example.com/.well-known/oauth-protected-resource/v1', $this->resource()->metadataUrl);
    }

    /** @param array<string, mixed> $claims */
    #[DataProvider('refused')]
    public function testRefuses(array $claims, int $status): void
    {
        $result = $this->resource()->decide($this->request()->withHeader('Authorization', 'Bearer ' . $this->jwt($claims)));

        self::assertInstanceOf(ZitadelRefuse::class, $result);
        self::assertSame($status, $result->status);
        self::assertStringContainsString('resource_metadata=', (string) $result->challenge?->toHeader());
    }

    /** @return iterable<string, array{array<string, mixed>, int}> */
    public static function refused(): iterable
    {
        yield 'another audience' => [['aud' => 'https://api.example.com/v2'], 401];
        yield 'expired' => [['exp' => 1], 401];
        yield 'bound token' => [['cnf' => ['jkt' => 'x']], 401];
        yield 'missing scope' => [['scope' => 'other'], 403];
        yield 'a service' => [['auth_time' => null, 'client_id' => 'u'], 403];
    }

    public function testRefusesNoTokenAndAmbiguousRequests(): void
    {
        $resource = $this->resource();

        self::assertSame(401, $resource->decide($this->request())->status ?? 0);
        self::assertSame(400, $resource->decide($this->request(query: ['access_token' => 'x']))->status ?? 0);
        self::assertSame(400, $resource->decide($this->request()->withHeader('Authorization', ['Bearer a', 'Bearer b']))->status ?? 0);
    }

    public function testAnswers503WhenTheServerIsDown(): void
    {
        $this->issuer->answer('/.well-known/openid-configuration', [], 503);
        $result = $this->resource()->decide($this->request()->withHeader('Authorization', 'Bearer ' . $this->jwt([])));

        self::assertInstanceOf(ZitadelRefuse::class, $result);
        self::assertSame(503, $result->status);
    }

    private function resource(): \Zitadel\Auth\Resource\ZitadelProtectedResource
    {
        return $this->auth()->resource(new ZitadelResourceUrl(self::API), scopes: [new ZitadelScope('read')]);
    }

    /** @param array<string, mixed> $claims */
    private function jwt(array $claims): string
    {
        $now = $this->clock->now()->getTimestamp();

        return $this->issuer->sign([...['aud' => self::API, 'sub' => 'u', 'auth_time' => $now, 'scope' => 'read'], ...$claims], $now);
    }
}
