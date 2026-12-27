<?php

declare(strict_types=1);

namespace Zitadel\Auth\Symfony\Tests\Testing;

use PHPUnit\Framework\TestCase;
use Symfony\Bundle\FrameworkBundle\KernelBrowser;
use Zitadel\Auth\Symfony\Testing\InteractsWithZitadel;
use Zitadel\Auth\Symfony\Tests\Fixtures;
use Zitadel\Auth\Symfony\Tests\Kernel;

final class InteractsWithZitadelTest extends TestCase
{
    use InteractsWithZitadel;

    public function testLogsTheBrowserIn(): void
    {
        $client = new KernelBrowser(Fixtures::kernel(new Kernel()));

        self::loginWithZitadel($client, 'grace', roles: ['admin'], team: 'acme');
        $client->request('GET', '/team/acme');
        restore_exception_handler();

        self::assertSame(200, $client->getResponse()->getStatusCode());
    }
}
