<?php

declare(strict_types=1);

namespace Zitadel\Auth\Symfony\Tests;

use PHPUnit\Framework\TestCase;
use Symfony\Component\Config\Definition\Exception\InvalidConfigurationException;
use Symfony\Component\HttpFoundation\Request;
use Zitadel\Auth\ZitadelAuth;

final class ZitadelBundleTest extends TestCase
{
    public function testConnectsTheLibrary(): void
    {
        $kernel = Fixtures::kernel(new Kernel());

        self::assertInstanceOf(ZitadelAuth::class, $kernel->getContainer()->get(ZitadelAuth::class));
    }

    public function testRefusesAnAssuranceThatAsksForNothing(): void
    {
        // The second one holds a value that is no text, which would be left out.
        foreach ([[], ['mfa' => true, 'acr' => [2]]] as $assurance) {
            $kernel = new Kernel(['assurances' => ['payment' => $assurance]]);
            try {
                $kernel->boot();
                self::fail('the assurance was accepted');
            } catch (InvalidConfigurationException $e) {
                self::assertStringContainsString('An assurance needs', $e->getMessage());
            } finally {
                restore_exception_handler();
            }
        }
    }

    public function testRefusesAnUnknownKindOfCaller(): void
    {
        $this->expectException(InvalidConfigurationException::class);
        $kernel = new Kernel(['resources' => ['orders' => ['url' => 'https://orders.example.com', 'callers' => ['robot']]]]);

        try {
            $kernel->boot();
        } finally {
            restore_exception_handler();
        }
    }

    public function testSendsAGuestOfTheHostedModeToTheLoginPage(): void
    {
        $kernel = new Kernel([
            'issuer' => null, 'client_id' => null, 'client_secret' => null, 'redirect_url' => null, 'secret' => null,
            'url' => 'https://id.example.com', 'project_id' => 'abc', 'project_secret' => 's',
        ]);

        try {
            $response = $kernel->handle(Request::create('/who?tab=1', server: ['HTTP_ACCEPT' => 'text/html']));
            self::assertSame('/login?next=%2Fwho%3Ftab%3D1', $response->headers->get('Location'));
            self::assertSame(404, $kernel->handle(Request::create('/auth/login'))->getStatusCode());
        } finally {
            restore_exception_handler();
        }
    }
}
