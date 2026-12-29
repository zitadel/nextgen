<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Policy;

use PHPUnit\Framework\Attributes\DataProvider;
use Zitadel\Auth\Policy\ZitadelServerCard;
use Zitadel\Auth\Tests\McpTestCase;

final class CardTest extends McpTestCase
{
    #[DataProvider('serverCardAndCatalogCases')]
    public function testServerCardAndCatalog(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure(self): void}> */
    public static function serverCardAndCatalogCases(): iterable
    {
        yield 'describes the endpoint and nothing about its tools' => [static fn(self $t) => $t->servesTheCard()];
        yield 'needs a name' => [static fn(self $t) => $t->refusesACardWithout('', '1', 'Todos.')];
        yield 'needs a version' => [static fn(self $t) => $t->refusesACardWithout('com.example/todos', '', 'Todos.')];
        yield 'needs a description' => [static fn(self $t) => $t->refusesACardWithout('com.example/todos', '1', '')];
        yield 'lists the cards' => [static fn(self $t) => $t->listsTheCardInTheCatalog()];
        yield 'takes only GET and HEAD' => [static fn(self $t) => $t->takesOnlyGetAndHead()];
        yield 'keeps its values' => [static fn(self $t) => $t->keepsItsValues()];
    }

    private function keepsItsValues(): void
    {
        self::assertSame('n', new ZitadelServerCard('n', '1', 'd')->name);
    }

    private function servesTheCard(): void
    {
        $card = $this->endpoint()->serverCard(new ZitadelServerCard('com.example/todos', '1', 'Todos.'))->handle($this->request());

        self::assertSame(200, $card->getStatusCode());
        self::assertStringContainsString('"url":"' . self::URL . '"', (string) $card->getBody());
        self::assertSame('*', $card->getHeaderLine('Access-Control-Allow-Origin'));
    }

    private function takesOnlyGetAndHead(): void
    {
        $card = $this->endpoint()->serverCard(new ZitadelServerCard('com.example/todos', '1', 'Todos.'))->handle($this->request(method: 'POST'));

        self::assertSame(405, $card->getStatusCode());
    }

    private function refusesACardWithout(string $name, string $version, string $description): void
    {
        self::assertSame(500, $this->endpoint()->serverCard(new ZitadelServerCard($name, $version, $description))->handle($this->request())->getStatusCode());
    }

    private function listsTheCardInTheCatalog(): void
    {
        self::assertStringContainsString(self::URL . '/server-card', (string) $this->endpoint()->aiCatalog()->handle($this->request())->getBody());
    }
}
