<?php

declare(strict_types=1);

namespace Zitadel\Auth\Symfony\Tests;

use Nyholm\Psr7\Factory\Psr17Factory;
use PHPUnit\Framework\TestCase;
use Symfony\Component\HttpFoundation\Cookie;
use Symfony\Component\HttpFoundation\Request;
use Symfony\Component\HttpFoundation\Response;
use Zitadel\Auth\Dialect\ZitadelPrincipal;
use Zitadel\Auth\Session\ZitadelCookie;
use Zitadel\Auth\Session\ZitadelSessions;
use Zitadel\Auth\Symfony\ZitadelRequestAdapter;

final class ZitadelRequestAdapterTest extends TestCase
{
    public function testKeepsTheQueryAsSentAndTheCookies(): void
    {
        $request = Request::create('http://localhost/a?b=2&a=1', cookies: ['c' => 'd']);
        $request->attributes->set(ZitadelPrincipal::class, $principal = Fixtures::principal());

        $psr = $this->adapter()->toPsr($request);

        self::assertSame('b=2&a=1', $psr->getUri()->getQuery());
        self::assertSame(['c' => 'd'], $psr->getCookieParams());
        self::assertSame($principal, $psr->getAttribute(ZitadelPrincipal::class));
    }

    public function testReadsTheBody(): void
    {
        $request = Request::create('http://localhost/a', 'POST', content: 'hello');

        self::assertSame('hello', (string) $this->adapter()->toPsrWithBody($request)->getBody());
    }

    public function testConvertsAResponse(): void
    {
        $response = new Psr17Factory()->createResponse(201)->withHeader('X-A', 'b');

        $symfony = $this->adapter()->toSymfony($response);

        self::assertSame(201, $symfony->getStatusCode());
        self::assertSame('b', $symfony->headers->get('X-A'));
    }

    public function testKeepsACookieOfTheApplication(): void
    {
        $response = new Response();
        $response->headers->setCookie(Cookie::create('a', 'app'));

        $this->adapter()->addCookies([new ZitadelCookie('a', 'library', 60), new ZitadelCookie('b', 'two', 60)], $response);

        $values = [];
        foreach ($response->headers->getCookies() as $cookie) {
            $values[$cookie->getName()] = $cookie->getValue();
        }
        self::assertSame(['a' => 'app', 'b' => 'two'], $values);
    }

    private function adapter(): ZitadelRequestAdapter
    {
        return new ZitadelRequestAdapter(new Psr17Factory());
    }

    public function testKeepsTheQueryAsSentWithTheBody(): void
    {
        $request = Request::create('http://localhost/a?b=2&a=1', 'POST', content: 'hello');

        $psr = $this->adapter()->toPsrWithBody($request);

        self::assertSame('b=2&a=1', $psr->getUri()->getQuery());
    }

    public function testCarriesTheVerdictOfTheHostedMode(): void
    {
        $request = Request::create('http://localhost/a');
        $request->attributes->set(ZitadelSessions::CHECKED, true);

        self::assertTrue($this->adapter()->toPsr($request)->getAttribute(ZitadelSessions::CHECKED));
    }
}
