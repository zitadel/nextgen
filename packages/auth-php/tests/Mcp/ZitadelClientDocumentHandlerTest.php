<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Mcp;

use Zitadel\Auth\Mcp\ZitadelClientDocument;
use Zitadel\Auth\Mcp\ZitadelClientDocumentHandler;
use Zitadel\Auth\Mcp\ZitadelClientInfo;
use Zitadel\Auth\Tests\AuthTestCase;

final class ZitadelClientDocumentHandlerTest extends AuthTestCase
{
    public function testServesTheDocumentToReadersOnly(): void
    {
        $document = new ZitadelClientDocument('https://app.test/c', new ZitadelClientInfo('App', ['https://app.test/cb']));
        $handler = new ZitadelClientDocumentHandler($document, $this->http());

        self::assertStringContainsString('"client_id":"https://app.test/c"', (string) $handler->handle($this->request())->getBody());
        self::assertSame(405, $handler->handle($this->request(method: 'POST'))->getStatusCode());
    }
}
