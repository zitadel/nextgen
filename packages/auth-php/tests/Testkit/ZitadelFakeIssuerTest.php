<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Testkit;

use Nyholm\Psr7\Request;
use Zitadel\Auth\Tests\AuthTestCase;

final class ZitadelFakeIssuerTest extends AuthTestCase
{
    public function testServesDiscoveryAndSetAnswers(): void
    {
        $this->issuer->answer('/token', ['a' => 1], 400);

        self::assertSame(400, $this->issuer->sendRequest(new Request('POST', 'https://issuer.example.com/token', body: 'x=1'))->getStatusCode());
        self::assertSame(['x' => '1'], $this->issuer->lastForm());
        self::assertSame(404, $this->issuer->sendRequest(new Request('GET', 'https://issuer.example.com/nope'))->getStatusCode());
    }
}
