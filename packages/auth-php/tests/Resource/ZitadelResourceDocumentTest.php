<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Resource;

use Nyholm\Psr7\Factory\Psr17Factory;
use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Identifier\ZitadelIssuer;
use Zitadel\Auth\Identifier\ZitadelResourceUrl;
use Zitadel\Auth\Identifier\ZitadelScope;
use Zitadel\Auth\Resource\ZitadelResourceDocument;

final class ZitadelResourceDocumentTest extends TestCase
{
    public function testWritesTheMetadataOfRfc9728(): void
    {
        $document = new ZitadelResourceDocument(new ZitadelResourceUrl('https://api.test'), new ZitadelIssuer('https://a.test'), [new ZitadelScope('read')]);
        $response = $document->toResponse(new Psr17Factory(), new Psr17Factory());

        self::assertSame(
            '{"resource":"https://api.test","authorization_servers":["https://a.test"],"bearer_methods_supported":["header"],"scopes_supported":["read"]}',
            (string) $response->getBody(),
        );
    }
}
