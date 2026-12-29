<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Policy;

use PHPUnit\Framework\Attributes\DataProvider;
use Zitadel\Auth\Policy\ZitadelServerCard;
use Zitadel\Auth\Tests\McpTestCase;

final class CardTest extends McpTestCase
{
    public function testDescribesTheEndpointAndNothingAboutItsTools(): void
    {
        $card = $this->endpoint()->serverCard(new ZitadelServerCard('com.example/todos', '1', 'Todos.'))->handle($this->request());

        self::assertSame('*', $card->getHeaderLine('Access-Control-Allow-Origin'));
        self::assertSame(
            [
                'name' => 'com.example/todos',
                'version' => '1',
                'description' => 'Todos.',
                'remotes' => [[
                    'type' => 'streamable-http',
                    'url' => self::URL,
                    'supportedProtocolVersions' => ['2026-07-28', '2025-11-25', '2025-06-18'],
                ]],
            ],
            json_decode((string) $card->getBody(), true, 512, JSON_THROW_ON_ERROR),
        );
    }

    public function testTakesOnlyGetAndHead(): void
    {
        $card = $this->endpoint()->serverCard(new ZitadelServerCard('com.example/todos', '1', 'Todos.'))->handle($this->request(method: 'POST'));

        self::assertSame(405, $card->getStatusCode());
    }

    public function testListsTheCards(): void
    {
        self::assertStringContainsString(self::URL . '/server-card', (string) $this->endpoint()->aiCatalog()->handle($this->request())->getBody());
    }

    #[DataProvider('serverCardAndCatalogCases')]
    public function testServerCardAndCatalog(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure(self): void}> */
    public static function serverCardAndCatalogCases(): iterable
    {
        yield 'an incomplete card' => [static fn(self $t) => $t->refusesAnIncompleteCard()];
        yield 'keeps its values' => [static fn(self $t) => $t->keepsItsValues()];
    }

    private function keepsItsValues(): void
    {
        self::assertSame('n', new ZitadelServerCard('n', '1', 'd')->name);
    }

    private function refusesAnIncompleteCard(): void
    {
        self::assertSame(500, $this->endpoint()->serverCard(new ZitadelServerCard('', '', ''))->handle($this->request())->getStatusCode());
    }
}
