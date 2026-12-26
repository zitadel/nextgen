<?php

declare(strict_types=1);

namespace Zitadel\Auth\Testkit;

use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Authorize\ZitadelAuthorizeRequest;
use Zitadel\Auth\Authorize\ZitadelAuthorizeStepInterface;

/**
 * The rules of a step of the authorization request.
 *
 * Extend this class and return your implementation from the factory.
 */
abstract class ZitadelAuthorizeStepContract extends TestCase
{
    abstract protected function createStep(): ZitadelAuthorizeStepInterface;

    public function testKeepsTheParametersOfTheRequest(): void
    {
        $request = new ZitadelAuthorizeRequest(['client_id' => 'app', 'response_type' => 'code']);

        $prepared = $this->createStep()->prepare($request);

        foreach ($request->parameters as $name => $value) {
            self::assertSame($value, $prepared->parameters[$name] ?? null);
        }
    }
}
