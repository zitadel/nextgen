<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Policy;

use PHPUnit\Framework\Attributes\DataProvider;
use Zitadel\Auth\Failure\ZitadelCallbackInvalidException;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Failure\ZitadelPermissionMissingException;
use Zitadel\Auth\Failure\ZitadelServerRefusedException;
use Zitadel\Auth\Identifier\ZitadelResourceUrl;
use Zitadel\Auth\Policy\ZitadelMcpEndpoint;
use Zitadel\Auth\Policy\ZitadelUrlAnswer;
use Zitadel\Auth\Policy\ZitadelUrlQuestion;
use Zitadel\Auth\Session\ZitadelUserSession;
use Zitadel\Auth\Tests\McpTestCase;
use Zitadel\Auth\ZitadelAuthOptions;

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
        yield 'asks with a link, and takes the answer of that user once' => [static fn(self $t) => $t->asksTheUserOnAPageAndAcceptsTheAnswerOnce()];
        yield 'refuses another user, a changed link and an old question' => [static fn(self $t) => $t->refusesAnotherUserAChangedLinkAndAnOldQuestion()];
        yield 'a question it did not make' => [static fn(self $t) => $t->refusesAQuestionThatItDidNotMake()];
        yield 'an old question is refused' => [static fn(self $t) => $t->refusesAnOldQuestion()];
        yield 'completes only a question' => [static fn(self $t) => $t->completesOnlyAQuestion()];
        yield 'an empty message' => [static fn(self $t) => $t->refusesTheQuestion('/confirm', '', 600)];
        yield 'a life past one hour' => [static fn(self $t) => $t->refusesTheQuestion('/confirm', 'Confirm the deletion.', 3601)];
        yield 'keeps the answer of one issuer from answering the other' => [static fn(self $t) => $t->answerUnderOneIssuerDoesNotAnswerTheOther()];
        foreach (self::bad() as $name => $row) {
            yield 'path: ' . self::named($name, $row) => [static fn(self $t) => $t->allowsOnlyALocalPath(...$row)];
        }
        yield 'offers the consent page of the login server as a link' => [static fn(self $t) => $t->asksForConsentOnAnAllowedLink()];
        yield 'offers a link on a listed consent origin' => [static fn(self $t) => $t->offersALinkOnAListedConsentOrigin()];
        yield 'refuses the link https://other.example.com/consent' => [static fn(self $t) => $t->refusesTheConsentLink('https://other.example.com/consent')];
        yield 'refuses the link http://consent.example.com/page' => [static fn(self $t) => $t->refusesTheConsentLink('http://consent.example.com/page')];
        yield 'refuses the link https://user:pass@consent.example.com/page' => [static fn(self $t) => $t->refusesTheConsentLink('https://user:pass@consent.example.com/page')];
        yield 'refuses a consent origin that is not an https origin' => [static fn(self $t) => $t->refusesAConsentOriginThatIsNotHttps()];
        yield 'consent on another origin is refused' => [static fn(self $t) => $t->refusesAConsentLinkOnAnotherOrigin()];
        yield 'consent without URL mode says nothing of the link' => [static fn(self $t) => $t->refusesConsentWithoutUrlMode()];
    }

    private function asksForConsentOnAnAllowedLink(): void
    {
        $link = $this->issuer->issuer->value . '/consent?id=1';
        $asked = $this->endpoint()->askConsent($this->context('u', true), new ZitadelServerRefusedException('refused', serverError: 'consent_required', consentUrl: $link));

        self::assertFalse($asked->answered);
        self::assertStringContainsString($link, json_encode($asked->result(), JSON_THROW_ON_ERROR | JSON_UNESCAPED_SLASHES));

    }

    private function offersALinkOnAListedConsentOrigin(): void
    {
        $listed = 'https://consent.example.com/page';
        $options = new ZitadelAuthOptions(clock: $this->clock, consentOrigins: ['https://consent.example.com']);
        $endpoint = new ZitadelMcpEndpoint($this->auth($options), $this->catalog(), new ZitadelResourceUrl(self::URL));
        $offered = $endpoint->askConsent($this->context('u', true), new ZitadelServerRefusedException('refused', consentUrl: $listed));

        self::assertFalse($offered->answered);
        self::assertStringContainsString($listed, json_encode($offered->result(), JSON_THROW_ON_ERROR | JSON_UNESCAPED_SLASHES));
    }

    private function refusesTheConsentLink(string $consent): void
    {
        $options = new ZitadelAuthOptions(clock: $this->clock, consentOrigins: ['https://consent.example.com']);
        $endpoint = new ZitadelMcpEndpoint($this->auth($options), $this->catalog(), new ZitadelResourceUrl(self::URL));

        $this->throws(ZitadelServerRefusedException::class, fn() => $endpoint->askConsent($this->context('u', true), new ZitadelServerRefusedException('refused', consentUrl: $consent)));
    }

    private function refusesAConsentOriginThatIsNotHttps(): void
    {
        $this->throws(ZitadelConfigInvalidException::class, fn() => new ZitadelMcpEndpoint(
            $this->auth(new ZitadelAuthOptions(clock: $this->clock, consentOrigins: ['http://consent.example.com'])),
            $this->catalog(),
            new ZitadelResourceUrl(self::URL),
        ));
    }

    private function refusesAConsentLinkOnAnotherOrigin(): void
    {
        $endpoint = new ZitadelMcpEndpoint($this->auth(), $this->catalog(), new ZitadelResourceUrl(self::URL));
        $other = new ZitadelServerRefusedException('refused', consentUrl: 'https://evil.example.com/consent');
        $this->throws(ZitadelServerRefusedException::class, fn() => $endpoint->askConsent($this->context('u', true), $other));

        $http = new ZitadelServerRefusedException('refused', consentUrl: 'http://' . substr($this->issuer->issuer->value, 8) . '/consent');
        $this->throws(ZitadelServerRefusedException::class, fn() => $endpoint->askConsent($this->context('u', true), $http));

        $login = new ZitadelServerRefusedException('refused', consentUrl: 'https://u:p@' . substr($this->issuer->issuer->value, 8) . '/consent');
        $this->throws(ZitadelServerRefusedException::class, fn() => $endpoint->askConsent($this->context('u', true), $login));
    }

    private function refusesConsentWithoutUrlMode(): void
    {
        $link = $this->issuer->issuer->value . '/consent?id=1';
        $error = new ZitadelServerRefusedException('refused', serverError: 'consent_required', consentUrl: $link);
        try {
            $this->endpoint()->askConsent($this->context('u'), $error);
            self::fail('A consent page was offered to a client without URL mode.');
        } catch (ZitadelPermissionMissingException $e) {
            self::assertStringNotContainsString($link, $e->getMessage());
        }
    }

    private function asksTheUserOnAPageAndAcceptsTheAnswerOnce(): void
    {
        $endpoint = $this->endpoint();
        $context = $this->context('u');
        $question = new ZitadelUrlQuestion('/confirm', 'Confirm the deletion.');
        self::assertSame('u', $endpoint->caller($context)?->id->value);

        $asked = $endpoint->askUrl($context, $question);
        self::assertFalse($asked->answered);
        $json = json_encode($asked->result(), JSON_THROW_ON_ERROR | JSON_UNESCAPED_SLASHES);
        self::assertSame(1, preg_match('#https://mcp\.example\.com/confirm\?question=([A-Za-z0-9_-]+)#', $json, $match));
        $page = $this->request(query: ['question' => $match[1] ?? '']);

        try {
            $endpoint->urlAnswer($page->withAttribute(ZitadelUserSession::class, $this->session('other')));
            self::fail('Another user completed the question.');
        } catch (ZitadelPermissionMissingException) {
        }
        $endpoint->urlAnswer($page->withAttribute(ZitadelUserSession::class, $this->session('u')))->complete();
        self::assertTrue($endpoint->askUrl($context, $question)->answered);
        self::assertFalse($endpoint->askUrl($context, $question)->answered);
    }

    private function answerUnderOneIssuerDoesNotAnswerTheOther(): void
    {
        $endpoint = $this->endpoint();
        $other = new ZitadelMcpEndpoint($this->authOf($this->otherIssuer()), $this->catalog(), new ZitadelResourceUrl(self::URL));
        $context = $this->context('u');
        $question = new ZitadelUrlQuestion('/confirm', 'Confirm the deletion.');

        $asked = $endpoint->askUrl($context, $question);
        $json = json_encode($asked->result(), JSON_THROW_ON_ERROR | JSON_UNESCAPED_SLASHES);
        self::assertSame(1, preg_match('#https://mcp\.example\.com/confirm\?question=([A-Za-z0-9_-]+)#', $json, $match));
        $page = $this->request(query: ['question' => $match[1] ?? ''])->withAttribute(ZitadelUserSession::class, $this->session('u'));
        $endpoint->urlAnswer($page)->complete();

        self::assertFalse($other->askUrl($context, $question)->answered);
        self::assertTrue($endpoint->askUrl($context, $question)->answered);
    }

    private function refusesAnotherUserAChangedLinkAndAnOldQuestion(): void
    {
        $endpoint = $this->endpoint();
        $context = $this->context('u');
        $asked = $endpoint->askUrl($context, new ZitadelUrlQuestion('/confirm', 'Confirm the deletion.'));
        $json = json_encode($asked->result(), JSON_THROW_ON_ERROR | JSON_UNESCAPED_SLASHES);
        self::assertSame(1, preg_match('#https://mcp\.example\.com/confirm\?question=([A-Za-z0-9_-]+)#', $json, $match));
        $question = $match[1] ?? '';

        $this->throws(ZitadelPermissionMissingException::class, fn() => $endpoint->urlAnswer($this->request(query: ['question' => $question])->withAttribute(ZitadelUserSession::class, $this->session('eve'))));
        $this->throws(ZitadelCallbackInvalidException::class, fn() => $endpoint->urlAnswer($this->request(query: ['question' => $question . 'x'])->withAttribute(ZitadelUserSession::class, $this->session('u'))));

        $this->clock->advance(601);
        $this->throws(ZitadelCallbackInvalidException::class, fn() => $endpoint->urlAnswer($this->request(query: ['question' => $question])->withAttribute(ZitadelUserSession::class, $this->session('u'))));
    }

    private function refusesAQuestionThatItDidNotMake(): void
    {
        $this->throws(ZitadelCallbackInvalidException::class, fn() => $this->endpoint()->urlAnswer($this->request(query: ['question' => 'forged'])));
    }

    private function refusesAnOldQuestion(): void
    {
        $endpoint = $this->endpoint();
        $context = $this->context('u');
        $asked = $endpoint->askUrl($context, new ZitadelUrlQuestion('/confirm', 'Confirm the deletion.'));
        $json = json_encode($asked->result(), JSON_THROW_ON_ERROR | JSON_UNESCAPED_SLASHES);
        self::assertSame(1, preg_match('#https://mcp\.example\.com/confirm\?question=([A-Za-z0-9_-]+)#', $json, $match));
        $page = $this->request(query: ['question' => $match[1] ?? ''])->withAttribute(ZitadelUserSession::class, $this->session('u'));

        $this->clock->advance(601);
        $this->throws(ZitadelCallbackInvalidException::class, fn() => $endpoint->urlAnswer($page));
    }

    private function refusesTheQuestion(string $path, string $message, int $lifeSeconds): void
    {
        $this->throws(ZitadelConfigInvalidException::class, fn() => new ZitadelUrlQuestion($path, $message, $lifeSeconds));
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
