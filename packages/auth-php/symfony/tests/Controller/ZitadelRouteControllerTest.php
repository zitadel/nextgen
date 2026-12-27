<?php

declare(strict_types=1);

namespace Zitadel\Auth\Symfony\Tests\Controller;

use Nyholm\Psr7\Factory\Psr17Factory;
use PHPUnit\Framework\TestCase;
use Symfony\Component\HttpFoundation\Request;
use Zitadel\Auth\Symfony\Controller\ZitadelRouteController;
use Zitadel\Auth\Symfony\Tests\Fixtures;
use Zitadel\Auth\Symfony\ZitadelRequestAdapter;

final class ZitadelRouteControllerTest extends TestCase
{
    public function testStartsALogin(): void
    {
        $response = $this->controller()(Request::create('http://localhost/auth/login'));

        self::assertStringStartsWith('https://issuer.example.com/authorize?', (string) $response->headers->get('Location'));
    }

    public function testRefusesALogoutThatTheFirewallDidNotCheck(): void
    {
        $this->expectException(\LogicException::class);

        $this->controller()(Request::create('http://localhost/auth/logout', 'POST'));
    }

    private function controller(): ZitadelRouteController
    {
        return new ZitadelRouteController(Fixtures::auth(), new ZitadelRequestAdapter(new Psr17Factory()));
    }
}
