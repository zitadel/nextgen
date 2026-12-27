<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Mcp;

use PHPUnit\Framework\Attributes\DataProvider;
use Zitadel\Auth\Failure\ZitadelCallbackInvalidException;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Failure\ZitadelPermissionMissingException;
use Zitadel\Auth\Mcp\ZitadelUrlAnswer;
use Zitadel\Auth\Mcp\ZitadelUrlQuestion;
use Zitadel\Auth\Session\ZitadelUserSession;

final class QuestionTest extends McpTestCase
{
    #[DataProvider('askURLCases')]
    public function testAskURL(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure(self): void}> */
    public static function askURLCases(): iterable
    {
        yield 'asks on a page and accepts once' => [static fn(self $t) => $t->asksTheUserOnAPageAndAcceptsTheAnswerOnce()];
        yield 'a question it did not make' => [static fn(self $t) => $t->refusesAQuestionThatItDidNotMake()];
        yield 'completes only a question' => [static fn(self $t) => $t->completesOnlyAQuestion()];
        foreach (self::bad() as $name => $row) {
            yield 'path: ' . self::named($name, $row) => [static fn(self $t) => $t->allowsOnlyALocalPath(...$row)];
        }
    }

    private function asksTheUserOnAPageAndAcceptsTheAnswerOnce(): void
    {
        $gate = $this->gate();
        $context = $this->context('u');
        $question = new ZitadelUrlQuestion('/confirm', 'Confirm the deletion.');
        self::assertSame('u', $gate->caller($context)?->id->value);

        $asked = $gate->askUrl($context, $question);
        self::assertFalse($asked->answered);
        $json = json_encode($asked->result(), JSON_THROW_ON_ERROR | JSON_UNESCAPED_SLASHES);
        self::assertSame(1, preg_match('#https://mcp\.example\.com/confirm\?question=([A-Za-z0-9_-]+)#', $json, $match));
        $page = $this->request(query: ['question' => $match[1] ?? '']);

        try {
            $gate->urlAnswer($page->withAttribute(ZitadelUserSession::class, $this->session('other')));
            self::fail('Another user completed the question.');
        } catch (ZitadelPermissionMissingException) {
        }
        $gate->urlAnswer($page->withAttribute(ZitadelUserSession::class, $this->session('u')))->complete();
        self::assertTrue($gate->askUrl($context, $question)->answered);
        self::assertFalse($gate->askUrl($context, $question)->answered);
    }

    private function refusesAQuestionThatItDidNotMake(): void
    {
        $this->throws(ZitadelCallbackInvalidException::class, fn() => $this->gate()->urlAnswer($this->request(query: ['question' => 'forged'])));
    }

    private function completesOnlyAQuestion(): void
    {
        self::assertNull(new ZitadelUrlAnswer(true)->result());
        $this->throws(ZitadelCallbackInvalidException::class, fn() => new ZitadelUrlAnswer(true)->complete());
    }

    private function allowsOnlyALocalPath(string $path): void
    {
        $this->throws(ZitadelConfigInvalidException::class, fn() => new ZitadelUrlQuestion($path, 'm'));
    }

    /** @return iterable<array{string}> */
    public static function bad(): iterable
    {
        yield ['//evil.test'];
        yield ['/\\evil.test'];
        yield ['x'];
        yield ['https://evil.test'];
        yield ['/a\\b'];
        yield ["/a\nb"];
        yield ['/a#b'];
    }
}
