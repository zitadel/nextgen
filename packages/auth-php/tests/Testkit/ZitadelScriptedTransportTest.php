<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Testkit;

use Nyholm\Psr7\Request;
use Nyholm\Psr7\Response;
use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Testkit\ZitadelScriptedTransport;

final class ZitadelScriptedTransportTest extends TestCase
{
    public function testAnswersAndRecords(): void
    {
        $transport = new ZitadelScriptedTransport(static fn(): Response => new Response(204));
        $request = new Request('GET', 'https://a.test');

        self::assertSame(204, $transport->sendRequest($request)->getStatusCode());
        self::assertSame([$request], $transport->requests);
    }
}
