<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Guard;

use Nyholm\Psr7\Response;
use Psr\Http\Message\ResponseInterface;
use Psr\Http\Message\ServerRequestInterface;
use Psr\Http\Server\RequestHandlerInterface;
use Zitadel\Auth\Guard\ZitadelGuardInterface;
use Zitadel\Auth\Guard\ZitadelGuardMiddleware;
use Zitadel\Auth\Guard\ZitadelProceed;
use Zitadel\Auth\Internal\RefuseAll;
use Zitadel\Auth\Tests\AuthTestCase;

final class ZitadelGuardMiddlewareTest extends AuthTestCase
{
    public function testNeverCallsTheHandlerOfARefusedRequest(): void
    {
        $response = new ZitadelGuardMiddleware(new RefuseAll(), $this->http())
            ->process($this->request(), $this->handler());

        self::assertSame(403, $response->getStatusCode());
    }

    public function testRunsTheHandlerWhenTheGuardProceeds(): void
    {
        $guard = new class implements ZitadelGuardInterface {
            public function decide(ServerRequestInterface $request): ZitadelProceed
            {
                return new ZitadelProceed(headers: ['X-Checked' => '1']);
            }
        };
        $response = new ZitadelGuardMiddleware($guard, $this->http())->process($this->request(), $this->handler());

        self::assertSame(200, $response->getStatusCode());
        self::assertSame('1', $response->getHeaderLine('X-Checked'));
    }

    private function handler(): RequestHandlerInterface
    {
        return new class implements RequestHandlerInterface {
            public function handle(ServerRequestInterface $request): ResponseInterface
            {
                return new Response();
            }
        };
    }
}
