<?php

declare(strict_types=1);

namespace Zitadel\Auth\Laravel\Tests\Testing;

use Illuminate\Http\Request;
use Illuminate\Support\Facades\Auth;
use Illuminate\Support\Facades\Route;
use Orchestra\Testbench\TestCase;
use Zitadel\Auth\Dialect\ZitadelPrincipal;
use Zitadel\Auth\Identifier\ZitadelTeamId;
use Zitadel\Auth\Laravel\Testing\InteractsWithZitadel;
use Zitadel\Auth\Laravel\ZitadelServiceProvider;

final class InteractsWithZitadelTest extends TestCase
{
    use InteractsWithZitadel;

    #[\Override]
    protected function getPackageProviders($app): array
    {
        return [ZitadelServiceProvider::class];
    }

    #[\Override]
    protected function defineRoutes($router): void
    {
        Route::get('/me', static function (Request $request): array {
            $principal = $request->attributes->get(ZitadelPrincipal::class);
            if (!$principal instanceof ZitadelPrincipal) {
                return ['user' => null];
            }

            return [
                'user' => Auth::guard('zitadel')->id(),
                'team' => $principal->team?->value,
                'roles' => array_map(strval(...), $principal->roles(new ZitadelTeamId('acme'))),
                'scopes' => array_map(strval(...), $principal->scopes),
                'given_name' => $principal->claims->string('given_name'),
            ];
        });
    }

    public function testLogsInAUserWithoutAnySetting(): void
    {
        $this->actingAsZitadel('ada', ['admin'], ['orders:read'], 'acme', ['given_name' => 'Ada'])
            ->getJson('/me')
            ->assertExactJson([
                'user' => 'ada',
                'team' => 'acme',
                'roles' => ['admin'],
                'scopes' => ['orders:read'],
                'given_name' => 'Ada',
            ]);
    }

    public function testSendsNoRequestOverTheNetwork(): void
    {
        $this->actingAsZitadel('ada')->get('/me')->assertOk();

        self::assertSame([], $this->zitadelIssuer?->requests);
    }

    public function testReplacesTheUserOfAnEarlierCall(): void
    {
        $this->actingAsZitadel('ada');

        $this->actingAsZitadel('grace')->getJson('/me')->assertJsonPath('user', 'grace');
    }

    public function testKeepsTheSettingsOfTheApplication(): void
    {
        config()->set('zitadel.issuer', 'https://login.example.org');

        $this->actingAsZitadel();

        self::assertSame('https://login.example.org', $this->zitadelIssuer?->issuer->value);
    }
}
