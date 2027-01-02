<?php

declare(strict_types=1);

namespace Zitadel\Auth\Testkit;

use PHPUnit\Framework\TestCase;
use Psr\Http\Message\ServerRequestInterface;
use Zitadel\Auth\Session\ZitadelCookie;
use Zitadel\Auth\Session\ZitadelUserSession;
use Zitadel\Auth\Session\ZitadelUserSessionSourceInterface;

/**
 * The rules of a session source that the application writes.
 *
 * Extend this class and return your implementation from the factory.
 */
abstract class ZitadelUserSessionSourceContract extends TestCase
{
    /** Every call gives a source on the same storage. */
    abstract protected function createSource(): ZitadelUserSessionSourceInterface;

    abstract protected function createSession(): ZitadelUserSession;

    /**
     * A request that carries these cookies.
     *
     * @param array<string, string> $cookies
     */
    abstract protected function createRequest(array $cookies): ServerRequestInterface;

    public function testLoadsWhatItSavedAndNothingElse(): void
    {
        $source = $this->createSource();
        self::assertNull($source->load($this->createRequest([])));
        $session = $this->createSession();

        $cookies = $this->jar($source->save($session));
        $loaded = $source->load($this->createRequest($cookies));

        self::assertSame($session->userId->value, $loaded?->userId->value);
        foreach ($cookies as $name => $value) {
            self::assertNull($source->load($this->createRequest([$name => 'x' . $value])));
        }
    }

    public function testDeletesTheCookiesAtTheEnd(): void
    {
        $source = $this->createSource();
        $session = $this->createSession();
        self::assertNotSame([], $source->save($session));

        foreach ($source->end($session) as $cookie) {
            self::assertSame(0, $cookie->maxAge);
        }
    }

    /**
     * @param list<ZitadelCookie> $cookies
     * @return array<string, string>
     */
    private function jar(array $cookies): array
    {
        $jar = [];
        foreach ($cookies as $cookie) {
            if ($cookie->maxAge > 0) {
                $jar[$cookie->name] = $cookie->value;
            }
        }

        return $jar;
    }
}
