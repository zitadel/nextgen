<?php

declare(strict_types=1);

namespace Zitadel\Auth\Symfony\Tests\Controller;

use Nyholm\Psr7\Factory\Psr17Factory;
use PHPUnit\Framework\TestCase;
use Symfony\Component\HttpFoundation\Request;
use Symfony\Component\HttpKernel\Exception\NotFoundHttpException;
use Zitadel\Auth\Symfony\Controller\ZitadelResourceMetadataController;
use Zitadel\Auth\Symfony\Tests\Fixtures;
use Zitadel\Auth\Symfony\ZitadelAuthFactory;
use Zitadel\Auth\Symfony\ZitadelRequestAdapter;

final class ZitadelResourceMetadataControllerTest extends TestCase
{
    public function testServesTheDocumentOfTheResourceOfThePath(): void
    {
        $response = $this->controller()(Request::create('/.well-known/oauth-protected-resource/orders'));

        self::assertStringContainsString('"resource":"https://api.example.com/orders"', (string) $response->getContent());
    }

    public function testKnowsNoOtherPath(): void
    {
        $this->expectException(NotFoundHttpException::class);

        $this->controller()(Request::create('/.well-known/oauth-protected-resource/other'));
    }

    private function controller(): ZitadelResourceMetadataController
    {
        $factory = new Psr17Factory();
        $resource = ZitadelAuthFactory::resource(Fixtures::auth(), ['url' => 'https://api.example.com/orders']);

        return new ZitadelResourceMetadataController([$resource], new ZitadelRequestAdapter($factory), $factory);
    }
}
