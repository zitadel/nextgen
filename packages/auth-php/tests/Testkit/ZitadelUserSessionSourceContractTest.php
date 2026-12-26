<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Testkit;

use Nyholm\Psr7\ServerRequest;
use Psr\Http\Message\ServerRequestInterface;
use Zitadel\Auth\Config\ZitadelLifetime;
use Zitadel\Auth\Credential\ZitadelAccessToken;
use Zitadel\Auth\Credential\ZitadelSealer;
use Zitadel\Auth\Credential\ZitadelSecret;
use Zitadel\Auth\Grant\ZitadelTokenSet;
use Zitadel\Auth\Identifier\ZitadelSessionId;
use Zitadel\Auth\Identifier\ZitadelUserId;
use Zitadel\Auth\Session\ZitadelCookieSession;
use Zitadel\Auth\Session\ZitadelUserSession;
use Zitadel\Auth\Session\ZitadelUserSessionSourceInterface;
use Zitadel\Auth\Testkit\ZitadelFixedClock;
use Zitadel\Auth\Testkit\ZitadelUserSessionSourceContract;

final class ZitadelUserSessionSourceContractTest extends ZitadelUserSessionSourceContract
{
    #[\Override]
    protected function createSource(): ZitadelUserSessionSourceInterface
    {
        return new ZitadelCookieSession(
            new ZitadelSealer([new ZitadelSecret(str_repeat('k', 32))]),
            new ZitadelLifetime(new \DateInterval('PT1H'), new \DateInterval('PT8H')),
            new ZitadelFixedClock(1_700_000_000),
        );
    }

    #[\Override]
    protected function createRequest(array $cookies): ServerRequestInterface
    {
        return new ServerRequest('GET', 'https://app.example.com/')->withCookieParams($cookies);
    }

    #[\Override]
    protected function createSession(): ZitadelUserSession
    {
        return new ZitadelUserSession(
            new ZitadelSessionId('s'),
            new ZitadelUserId('u'),
            new ZitadelTokenSet(new ZitadelAccessToken('a')),
            1_700_000_000,
            1_700_000_000,
            new ZitadelFixedClock(1_700_000_000),
        );
    }
}
