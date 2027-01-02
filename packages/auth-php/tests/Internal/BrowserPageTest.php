<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Internal;

use Nyholm\Psr7\ServerRequest;
use PHPUnit\Framework\Attributes\TestWith;
use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Failure\ZitadelErrorCode;
use Zitadel\Auth\Internal\BrowserPage;
use Zitadel\Auth\Session\ZitadelCookie;

final class BrowserPageTest extends TestCase
{
    /** @param list<string> $accepts */
    #[TestWith(['GET', ['text/html'], true], 'a page load')]
    #[TestWith(['HEAD', ['text/html'], true], 'a head of a page')]
    #[TestWith(['GET', ['TEXT/HTML; q=0.9'], true], 'a media type in any case with a parameter')]
    #[TestWith(['GET', ['application/xhtml+xml, text/html;q=0.8'], true], 'one of several media types')]
    #[TestWith(['GET', ['application/json', 'text/html'], true], 'a second Accept header')]
    #[TestWith(['GET', ['application/json'], false], 'JSON')]
    #[TestWith(['GET', ['text/html-sandboxed'], false], 'a media type that only starts with text/html')]
    #[TestWith(['GET', [], false], 'no Accept header')]
    #[TestWith(['POST', ['text/html'], false], 'a write')]
    #[TestWith(['DELETE', ['text/html'], false], 'a delete')]
    public function testAPageLoadIsAGetOrAHeadThatAcceptsHtml(string $method, array $accepts, bool $page): void
    {
        $request = new ServerRequest($method, 'https://app.example.com/orders');
        foreach ($accepts as $accept) {
            $request = $request->withAddedHeader('Accept', $accept);
        }

        self::assertSame($page, BrowserPage::of($request));
    }

    public function testARequestWithAnAuthorizationHeaderIsNotAPageLoad(): void
    {
        $request = new ServerRequest('GET', 'https://app.example.com/orders', ['Accept' => 'text/html', 'Authorization' => 'Bearer abc']);

        self::assertFalse(BrowserPage::of($request));
    }

    public function testAPageLoadIsSentToTheLoginWithoutAChallenge(): void
    {
        $refused = BrowserPage::unauthenticated(new ServerRequest('GET', 'https://app.example.com/', ['Accept' => 'text/html']));

        self::assertSame([401, ZitadelErrorCode::LoginRequired], [$refused->status, $refused->errorCode]);
        self::assertNull($refused->challenge);
    }

    public function testAnotherRequestGetsTheBearerChallenge(): void
    {
        $refused = BrowserPage::unauthenticated(new ServerRequest('GET', 'https://app.example.com/', ['Accept' => 'application/json']));

        self::assertSame([401, ZitadelErrorCode::LoginRequired], [$refused->status, $refused->errorCode]);
        self::assertSame('Bearer', $refused->challenge?->toHeader());
    }

    public function testAWriteGetsTheBearerChallengeEvenWhenItAcceptsHtml(): void
    {
        $refused = BrowserPage::unauthenticated(new ServerRequest('POST', 'https://app.example.com/', ['Accept' => 'text/html']));

        self::assertSame('Bearer', $refused->challenge?->toHeader());
    }

    public function testTheCookiesOfTheRefusalAreKept(): void
    {
        $cookie = new ZitadelCookie('kept', 'yes', 60);
        $refused = BrowserPage::unauthenticated(new ServerRequest('GET', 'https://app.example.com/'), [$cookie]);

        self::assertSame([$cookie], $refused->cookies);
    }
}
