<?php

declare(strict_types=1);

namespace Zitadel\Auth\Symfony\Tests\Command;

use PHPUnit\Framework\TestCase;
use Symfony\Component\Console\Tester\CommandTester;
use Zitadel\Auth\Symfony\Command\ZitadelCheckCommand;
use Zitadel\Auth\Symfony\Tests\Fixtures;
use Zitadel\Auth\ZitadelAuth;

final class ZitadelCheckCommandTest extends TestCase
{
    public function testAcceptsValidSettings(): void
    {
        $tester = new CommandTester(new ZitadelCheckCommand(static fn(): ZitadelAuth => Fixtures::auth()));

        self::assertSame(0, $tester->execute([]));
        self::assertStringContainsString('valid', $tester->getDisplay());
    }

    public function testSaysThatWebLoginIsOff(): void
    {
        $off = ['redirect_url' => null, 'secret' => null, 'session_idle' => null, 'session_max' => null];
        $tester = new CommandTester(new ZitadelCheckCommand(static fn(): ZitadelAuth => Fixtures::auth($off)));
        $tester->execute([]);

        self::assertStringContainsString('Web login is off', $tester->getDisplay());
    }

    public function testFailsAndNamesTheVariable(): void
    {
        $tester = new CommandTester(new ZitadelCheckCommand(static fn(): ZitadelAuth => Fixtures::auth(['client_secret' => ''])));

        self::assertSame(1, $tester->execute([]));
        self::assertStringContainsString('ZITADEL_CLIENT_SECRET', $tester->getDisplay());
    }
}
