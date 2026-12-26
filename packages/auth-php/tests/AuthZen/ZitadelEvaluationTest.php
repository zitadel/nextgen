<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\AuthZen;

use PHPUnit\Framework\TestCase;
use Zitadel\Auth\AuthZen\ZitadelEntity;
use Zitadel\Auth\AuthZen\ZitadelEvaluation;

final class ZitadelEvaluationTest extends TestCase
{
    public function testHasNoContextByDefault(): void
    {
        $evaluation = new ZitadelEvaluation(new ZitadelEntity('identity', 'u'), 'read', new ZitadelEntity('order', '1'));

        self::assertSame([], $evaluation->context);
    }
}
