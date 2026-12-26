<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Failure;

use Nyholm\Psr7\Factory\Psr17Factory;
use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Failure\ZitadelProblem;

final class ZitadelProblemTest extends TestCase
{
    public function testWritesAProblemResponse(): void
    {
        $factory = new Psr17Factory();
        $response = new ZitadelProblem('about:blank', 'Forbidden', 403, 'No role.')->toResponse($factory, $factory);

        self::assertSame(403, $response->getStatusCode());
        self::assertSame('application/problem+json', $response->getHeaderLine('Content-Type'));
        self::assertSame(
            '{"type":"about:blank","title":"Forbidden","status":403,"detail":"No role."}',
            (string) $response->getBody(),
        );
    }

    public function testLeavesOutAMissingDetail(): void
    {
        $factory = new Psr17Factory();
        $response = new ZitadelProblem('about:blank', 'Unauthorized', 401)->toResponse($factory, $factory);

        self::assertSame('{"type":"about:blank","title":"Unauthorized","status":401}', (string) $response->getBody());
    }
}
