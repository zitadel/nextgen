<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Guard;

use Nyholm\Psr7\Factory\Psr17Factory;
use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Failure\ZitadelChallenge;
use Zitadel\Auth\Failure\ZitadelErrorCode;
use Zitadel\Auth\Failure\ZitadelProblem;
use Zitadel\Auth\Guard\ZitadelRefuse;

final class ZitadelRefuseTest extends TestCase
{
    public function testWritesStatusChallengeAndProblem(): void
    {
        $refuse = new ZitadelRefuse(
            401,
            ZitadelErrorCode::TokenInvalid,
            new ZitadelChallenge('Bearer', ['error' => 'invalid_token']),
            new ZitadelProblem('about:blank', 'no', 401),
            ['X-A' => 'b'],
        );
        $response = $refuse->toResponse(new Psr17Factory(), new Psr17Factory());

        self::assertSame(401, $response->getStatusCode());
        self::assertSame('Bearer error="invalid_token"', $response->getHeaderLine('WWW-Authenticate'));
        self::assertSame('application/problem+json', $response->getHeaderLine('Content-Type'));
        self::assertSame('b', $response->getHeaderLine('X-A'));
    }
}
