<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Mcp;

use PHPUnit\Framework\Attributes\DataProvider;
use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Identifier\ZitadelIssuer;
use Zitadel\Auth\Mcp\ZitadelClientDocument;
use Zitadel\Auth\Mcp\ZitadelClientInfo;
use Zitadel\Auth\Metadata\ZitadelServerMetadata;

final class ZitadelClientDocumentTest extends TestCase
{
    public function testDescribesAPublicClientForServersThatReadDocuments(): void
    {
        $document = new ZitadelClientDocument('https://app.test/client.json', new ZitadelClientInfo('App', ['https://app.test/cb']));
        $issuer = new ZitadelIssuer('https://a.test');
        $reads = ZitadelServerMetadata::fromArray($issuer, ['issuer' => 'https://a.test', 'client_id_metadata_document_supported' => true]);

        self::assertSame('none', $document->jsonSerialize()['token_endpoint_auth_method']);
        self::assertSame('https://app.test/client.json', $document->client($reads)?->clientId->value);
        self::assertNull($document->client(ZitadelServerMetadata::fromArray($issuer, ['issuer' => 'https://a.test'])));
    }

    #[DataProvider('badIds')]
    public function testRefusesABadAddress(string $url): void
    {
        $this->expectException(ZitadelConfigInvalidException::class);

        new ZitadelClientDocument($url, new ZitadelClientInfo('App', ['https://app.test/cb']));
    }

    /** @return iterable<array{string}> */
    public static function badIds(): iterable
    {
        yield ['http://app.test/client.json'];
        yield ['https://app.test'];
        yield ['https://app.test/'];
        yield ['https://app.test/a/../b'];
        yield ['https://user@app.test/c'];
        yield ['https://app.test/c#f'];
    }

    public function testRefusesANegativeCacheTime(): void
    {
        $negative = new \DateInterval('PT1H');
        $negative->invert = 1;
        $this->expectException(\Zitadel\Auth\Failure\ZitadelConfigInvalidException::class);

        new ZitadelClientDocument('https://app.example.com/client.json', new \Zitadel\Auth\Mcp\ZitadelClientInfo('App', ['https://app.example.com/cb']), $negative);
    }

    public function testPublishesTheKeyOfItsSigner(): void
    {
        $key = openssl_pkey_new(['private_key_type' => OPENSSL_KEYTYPE_EC, 'curve_name' => 'prime256v1']);
        self::assertNotFalse($key);
        openssl_pkey_export($key, $pem);
        self::assertIsString($pem);
        $signer = new \Zitadel\Auth\Jose\ZitadelPemSigner(new \Zitadel\Auth\Credential\ZitadelSecret($pem), 'ES256');
        $document = new ZitadelClientDocument(
            'https://app.example.com/client.json',
            new \Zitadel\Auth\Mcp\ZitadelClientInfo('App', ['https://app.example.com/cb']),
            signer: $signer,
        )->jsonSerialize();

        self::assertSame('private_key_jwt', $document['token_endpoint_auth_method']);
        self::assertArrayHasKey('jwks', $document);
    }
}
