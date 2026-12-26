<?php

declare(strict_types=1);

namespace Zitadel\Auth\Laravel\Tests\Console;

use Orchestra\Testbench\TestCase;
use Zitadel\Auth\Laravel\ZitadelServiceProvider;
use Zitadel\Auth\Testkit\ZitadelScriptedTransport;

final class ZitadelCheckCommandTest extends TestCase
{
    #[\Override]
    protected function getPackageProviders($app): array
    {
        return [ZitadelServiceProvider::class];
    }

    public function testAcceptsTheSettingsWithoutANetworkCall(): void
    {
        $transport = new ZitadelScriptedTransport(static fn() => throw new \LogicException('No call is expected.'));
        app()->instance('zitadel.client', $transport);
        $this->settings([
            'redirect_url' => 'https://app.example.com/auth/callback',
            'secret' => str_repeat('s', 32),
            'session_idle' => 60,
            'session_max' => 120,
        ]);

        $this->check()->expectsOutput('The settings are valid.')->assertExitCode(0)->run();

        self::assertSame([], $transport->requests);
    }

    public function testSaysThatWebLoginIsOff(): void
    {
        $this->settings([]);

        $this->check()->expectsOutputToContain('Web login is off')->assertExitCode(0);
    }

    public function testNamesTheMissingVariable(): void
    {
        $this->check()->expectsOutputToContain('config_invalid: Invalid configuration "ZITADEL_ISSUER"')->assertExitCode(1);
    }

    public function testNamesTheLifetimeThatWebLoginNeeds(): void
    {
        $this->settings(['redirect_url' => 'https://app.example.com/auth/callback', 'secret' => str_repeat('s', 32)]);

        $this->check()->expectsOutputToContain('ZITADEL_SESSION_IDLE')->assertExitCode(1);
    }

    private function check(): \Illuminate\Testing\PendingCommand
    {
        $command = $this->artisan('zitadel:check');

        return $command instanceof \Illuminate\Testing\PendingCommand ? $command : self::fail('The output is not captured.');
    }

    /** @param array<string, string|int> $more */
    private function settings(array $more): void
    {
        config()->set('zitadel', ['issuer' => 'https://issuer.example.com', 'client_id' => 'app', ...$more]);
    }
}
