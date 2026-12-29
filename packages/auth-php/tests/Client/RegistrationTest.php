<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Client;

use PHPUnit\Framework\Attributes\DataProvider;
use Zitadel\Auth\Client\ZitadelClientDocument;
use Zitadel\Auth\Client\ZitadelClientDocumentHandler;
use Zitadel\Auth\Client\ZitadelClientInfo;
use Zitadel\Auth\Client\ZitadelFixedRegistration;
use Zitadel\Auth\Client\ZitadelRegisteredClient;
use Zitadel\Auth\Credential\ZitadelPublicCredential;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Identifier\ZitadelClientId;
use Zitadel\Auth\Identifier\ZitadelIssuer;
use Zitadel\Auth\Metadata\ZitadelServerMetadata;
use Zitadel\Auth\Tests\McpTestCase;

final class RegistrationTest extends McpTestCase
{
    #[DataProvider('clientDocumentProvider')]
    public function testClientDocument(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure(self): void}> */
    public static function clientDocumentProvider(): iterable
    {
        yield 'applies where the server reads documents' => [static fn(self $t) => $t->describesAPublicClientForServersThatReadDocuments()];
        yield 'refuses http://app.test/client.json' => [static fn(self $t) => $t->refusesABadAddress('http://app.test/client.json')];
        yield 'refuses https://app.test' => [static fn(self $t) => $t->refusesABadAddress('https://app.test')];
        yield 'refuses https://app.test/' => [static fn(self $t) => $t->refusesABadAddress('https://app.test/')];
        yield 'refuses https://app.test/a/../b' => [static fn(self $t) => $t->refusesABadAddress('https://app.test/a/../b')];
        yield 'refuses https://user@app.test/c' => [static fn(self $t) => $t->refusesABadAddress('https://user@app.test/c')];
        yield 'refuses https://app.test/c#f' => [static fn(self $t) => $t->refusesABadAddress('https://app.test/c#f')];
        yield 'a negative cache time' => [static fn(self $t) => $t->refusesANegativeCacheTime()];
        yield 'lists the public key of a signer' => [static fn(self $t) => $t->publishesTheKeyOfItsSigner()];
        yield 'needs a redirect address' => [static fn(self $t) => $t->needsARedirectAddress()];
        yield 'readers only' => [static fn(self $t) => $t->servesTheDocumentToReadersOnly()];
        yield 'serves itself with a lifetime' => [static fn(self $t) => $t->saysHowLongToCache()];
        yield 'says native for local redirect addresses only' => [static fn(self $t) => $t->saysNativeForLocalAddressesOnly()];
        yield 'its login server only' => [static fn(self $t) => $t->appliesToItsLoginServerOnly()];
        yield 'id and credential' => [static fn(self $t) => $t->keepsIdAndCredential()];
    }

    private function describesAPublicClientForServersThatReadDocuments(): void
    {
        $document = new ZitadelClientDocument('https://app.test/client.json', new ZitadelClientInfo('App', ['https://app.test/cb']));
        $issuer = new ZitadelIssuer('https://a.test');
        $reads = ZitadelServerMetadata::fromArray($issuer, ['issuer' => 'https://a.test', 'client_id_metadata_document_supported' => true]);

        self::assertSame('none', $document->jsonSerialize()['token_endpoint_auth_method']);
        self::assertSame('https://app.test/client.json', $document->client($reads)?->clientId->value);
        self::assertNull($document->client(ZitadelServerMetadata::fromArray($issuer, ['issuer' => 'https://a.test'])));
    }

    private function refusesABadAddress(string $url): void
    {
        $this->throws(ZitadelConfigInvalidException::class, fn() => new ZitadelClientDocument($url, new ZitadelClientInfo('App', ['https://app.test/cb'])));
    }

    private function refusesANegativeCacheTime(): void
    {
        $negative = new \DateInterval('PT1H');
        $negative->invert = 1;
        $this->throws(\Zitadel\Auth\Failure\ZitadelConfigInvalidException::class, fn() => new ZitadelClientDocument('https://app.example.com/client.json', new \Zitadel\Auth\Client\ZitadelClientInfo('App', ['https://app.example.com/cb']), $negative));
    }

    private function publishesTheKeyOfItsSigner(): void
    {
        $key = openssl_pkey_new(['private_key_type' => OPENSSL_KEYTYPE_EC, 'curve_name' => 'prime256v1']);
        self::assertNotFalse($key);
        openssl_pkey_export($key, $pem);
        self::assertIsString($pem);
        $signer = new \Zitadel\Auth\Jose\ZitadelPemSigner(new \Zitadel\Auth\Credential\ZitadelSecret($pem), 'ES256');
        $document = new ZitadelClientDocument(
            'https://app.example.com/client.json',
            new \Zitadel\Auth\Client\ZitadelClientInfo('App', ['https://app.example.com/cb']),
            signer: $signer,
        )->jsonSerialize();

        self::assertSame('private_key_jwt', $document['token_endpoint_auth_method']);
        self::assertArrayHasKey('jwks', $document);
    }

    private function needsARedirectAddress(): void
    {
        $this->throws(ZitadelConfigInvalidException::class, fn() => new ZitadelClientInfo('App', []));
    }

    private function servesTheDocumentToReadersOnly(): void
    {
        $document = new ZitadelClientDocument('https://app.test/c', new ZitadelClientInfo('App', ['https://app.test/cb']));
        $handler = new ZitadelClientDocumentHandler($document, $this->http());

        self::assertStringContainsString('"client_id":"https://app.test/c"', (string) $handler->handle($this->request())->getBody());
        self::assertSame(405, $handler->handle($this->request(method: 'POST'))->getStatusCode());
    }

    private function appliesToItsLoginServerOnly(): void
    {
        $registration = new ZitadelFixedRegistration(new ZitadelIssuer('https://a.test'), new ZitadelClientId('c'));
        $metadata = static fn(string $i): ZitadelServerMetadata => ZitadelServerMetadata::fromArray(new ZitadelIssuer($i), ['issuer' => $i]);

        self::assertSame('c', $registration->client($metadata('https://a.test'))?->clientId->value);
        self::assertNull($registration->client($metadata('https://b.test')));
    }

    private function keepsIdAndCredential(): void
    {
        $id = new ZitadelClientId('c');

        self::assertSame($id, new ZitadelRegisteredClient($id, new ZitadelPublicCredential($id))->clientId);
    }

    private function saysHowLongToCache(): void
    {
        $cached = new ZitadelClientDocumentHandler(
            new ZitadelClientDocument('https://a.example.com/oauth/client.json', new ZitadelClientInfo('Agent', ['https://a.example.com/cb']), new \DateInterval('PT1M')),
            $this->http(),
        );

        $response = $cached->handle($this->request());

        self::assertSame('public, max-age=60', $response->getHeaderLine('Cache-Control'));
        self::assertStringContainsString('"application_type":"web"', (string) $response->getBody());
        self::assertStringContainsString('"token_endpoint_auth_method":"none"', (string) $response->getBody());
        self::assertSame(405, $cached->handle($this->request(method: 'POST'))->getStatusCode());
    }

    private function saysNativeForLocalAddressesOnly(): void
    {
        $document = new ZitadelClientDocument('https://app.test/client.json', new ZitadelClientInfo('App', ['http://127.0.0.1/cb']));

        self::assertSame('native', $document->jsonSerialize()['application_type']);
    }
}
