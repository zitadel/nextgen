<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Middleware;

use PHPUnit\Framework\Attributes\DataProvider;
use Zitadel\Auth\Tests\AuthTestCase;

final class ZitadelRouteHandlerTest extends AuthTestCase
{
    #[DataProvider('routes')]
    public function testAnswersEachRoute(string $method, string $path, int $status): void
    {
        self::assertSame($status, $this->auth()->routes()->handle($this->request(method: $method, path: $path))->getStatusCode());
    }

    public function testLogsInForTheApiOfTheQuery(): void
    {
        $request = $this->request(query: ['resource' => 'https://pay.test'], path: '/auth/login');
        $location = $this->auth()->routes()->handle($request)->getHeaderLine('Location');

        self::assertStringContainsString('resource=https%3A%2F%2Fpay.test', $location);
    }

    /** @return iterable<array{string, string, int}> */
    public static function routes(): iterable
    {
        yield ['GET', '/auth/login', 302];
        yield ['GET', '/auth/callback', 400];
        yield ['GET', '/auth/logout', 405];
        yield ['POST', '/auth/logout', 303];
        yield ['GET', '/auth/logout/callback', 400];
        yield ['GET', '/auth/backchannel-logout', 404];
        yield ['GET', '/other', 404];
    }
}
