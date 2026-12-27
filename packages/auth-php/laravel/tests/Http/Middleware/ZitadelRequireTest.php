<?php

declare(strict_types=1);

namespace Zitadel\Auth\Laravel\Tests\Http\Middleware;

use Illuminate\Contracts\Auth\Authenticatable;
use Illuminate\Http\Request;
use Illuminate\Support\Facades\Auth;
use Illuminate\Support\Facades\Gate;
use Illuminate\Support\Facades\Route;
use Orchestra\Testbench\TestCase;
use PHPUnit\Framework\Attributes\DataProvider;
use Psr\Http\Message\ServerRequestInterface;
use Zitadel\Auth\Authorize\ZitadelAssurance;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Guard\ZitadelGuardInterface;
use Zitadel\Auth\Guard\ZitadelProceed;
use Zitadel\Auth\Laravel\Http\Middleware\ZitadelRequire;
use Zitadel\Auth\Laravel\Testing\InteractsWithZitadel;
use Zitadel\Auth\Laravel\ZitadelServiceProvider;
use Zitadel\Auth\Permission\ZitadelAnswer;
use Zitadel\Auth\Permission\ZitadelDeciderInterface;
use Zitadel\Auth\Permission\ZitadelQuestion;

final class ZitadelRequireTest extends TestCase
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
        $ok = static fn(): string => 'ok';
        $who = static fn(Request $request): array => [
            'user' => Auth::id(),
            'allowed' => Gate::allows('is-ada'),
        ];
        Route::get('/required', $who)->middleware(ZitadelRequire::login());
        Route::get('/authenticated', $who)->middleware('auth:zitadel');
        Route::get('/open', $who);
        Route::match(['GET', 'POST'], '/login', $ok)->middleware(ZitadelRequire::login());
        Route::get('/role', $ok)->middleware(ZitadelRequire::role('admin'));
        Route::get('/team-role', $ok)->middleware(ZitadelRequire::role('admin', team: 'other'));
        Route::get('/scope', $ok)->middleware(ZitadelRequire::scope('urn:orders,read'));
        Route::get('/can', $ok)->middleware(ZitadelRequire::can('orders.delete'));
        Route::get('/mfa', $ok)->middleware(ZitadelRequire::stepUp(new ZitadelAssurance(mfa: true)));
        Route::get('/recent', $ok)->middleware(ZitadelRequire::stepUp(new ZitadelAssurance(maxAge: new \DateInterval('PT5M'))));
        Route::get('/self', $ok)->middleware(ZitadelRequire::noActor());
        Route::get('/reject', $ok)->middleware(ZitadelRequire::reject());
        Route::get('/own', $ok)->middleware(ZitadelRequire::guard('own-guard'));
        Route::get('/wrong', $ok)->middleware(ZitadelRequire::guard(\stdClass::class));
        Route::get('/plain', $ok)->middleware(ZitadelRequire::class . ':admin');
    }

    /** @return iterable<string, array{string}> */
    public static function ways(): iterable
    {
        yield 'ZitadelRequire' => ['/required'];
        yield 'auth:zitadel' => ['/authenticated'];
    }

    #[DataProvider('ways')]
    public function testMakesTheCallerTheUserOfLaravel(string $path): void
    {
        Gate::define('is-ada', static fn(Authenticatable $user): bool => $user->getAuthIdentifier() === 'ada');

        $this->actingAsZitadel('ada')->getJson($path)->assertExactJson(['user' => 'ada', 'allowed' => true]);
    }

    public function testLeavesTheDefaultGuardOfOtherRoutesAlone(): void
    {
        $this->actingAsZitadel('ada')->get('/login')->assertOk();

        self::assertSame('zitadel', Auth::getDefaultDriver());
        Auth::shouldUse('web');
        $this->getJson('/open')->assertExactJson(['user' => null, 'allowed' => false]);
    }

    /** @return iterable<string, array{string, int}> */
    public static function answers(): iterable
    {
        yield 'a session' => ['/login', 200];
        yield 'the role' => ['/role', 200];
        yield 'the role in another team' => ['/team-role', 403];
        yield 'a scope with a comma' => ['/scope', 200];
        yield 'a login without a second factor' => ['/mfa', 302];
        yield 'a login of long ago' => ['/recent', 302];
        yield 'no actor' => ['/self', 200];
        yield 'a session at an API' => ['/reject', 200];
    }

    #[DataProvider('answers')]
    public function testAppliesTheGuardToTheCaller(string $path, int $status): void
    {
        $this->actingAsZitadel('ada', ['admin'], ['urn:orders,read'], 'acme')->get($path)->assertStatus($status);
    }

    /** @return iterable<string, array{string, string}> */
    public static function guarded(): iterable
    {
        // Only the login guard sends a GET to the login page.
        yield '/login' => ['POST', '/login'];
        foreach (['/role', '/scope', '/mfa', '/self', '/reject'] as $path) {
            yield $path => ['GET', $path];
        }
    }

    #[DataProvider('guarded')]
    public function testRefusesACallerWithoutASession(string $method, string $path): void
    {
        $this->actingAsZitadel();
        $this->unencryptedCookies = [];

        $this->call($method, $path, server: ['HTTP_ACCEPT' => 'application/json'])->assertUnauthorized();
    }

    public function testSendsABrowserToTheLogin(): void
    {
        $this->actingAsZitadel();
        $this->unencryptedCookies = [];

        $this->get('/login', ['Accept' => 'text/html'])->assertRedirect('/auth/login?return_to=%2Flogin');
    }

    public function testRefusesACallerWhoActsForAnother(): void
    {
        $this->actingAsZitadel('ada', claims: ['act' => ['sub' => 'support']])->get('/self')->assertForbidden();
    }

    public function testAsksTheDeciderAboutAnAction(): void
    {
        app()->instance(ZitadelDeciderInterface::class, new class implements ZitadelDeciderInterface {
            #[\Override]
            public function decide(array $questions): array
            {
                return array_map(static fn(ZitadelQuestion $q): ZitadelAnswer => new ZitadelAnswer(true, 'yes'), $questions);
            }
        });

        $this->actingAsZitadel()->get('/can')->assertOk();
    }

    public function testRunsAnOwnGuardOfTheContainer(): void
    {
        app()->bind('own-guard', static fn(): ZitadelGuardInterface => new class implements ZitadelGuardInterface {
            #[\Override]
            public function decide(ServerRequestInterface $request): ZitadelProceed
            {
                return new ZitadelProceed(headers: ['X-Own' => 'yes']);
            }
        });

        $this->actingAsZitadel()->get('/own')->assertOk()->assertHeader('X-Own', 'yes');
    }

    /** @return iterable<string, array{string}> */
    public static function mistakes(): iterable
    {
        yield 'an action without a decider' => ['/can'];
        yield 'a binding that is no guard' => ['/wrong'];
        yield 'a hand-written parameter' => ['/plain'];
    }

    #[DataProvider('mistakes')]
    public function testFailsForAMistakeOfTheSetup(string $path): void
    {
        $this->actingAsZitadel()->withoutExceptionHandling();

        $this->expectException(ZitadelConfigInvalidException::class);
        $this->get($path);
    }

    public function testRefusesAnEmptyRoleWhenTheRouteIsDefined(): void
    {
        $this->expectException(ZitadelConfigInvalidException::class);
        ZitadelRequire::role('');
    }

    public function testSendsAGuestOfTheHostedModeToTheLoginPageWithoutALoop(): void
    {
        config()->set('zitadel.url', 'https://id.example.com');
        config()->set('zitadel.project_id', 'abc');
        config()->set('zitadel.project_secret', 'secret');
        Route::get('/sign-in', static fn(): string => 'sign in')->middleware('auth:zitadel');
        config()->set('zitadel.login_path', '/sign-in');

        $this->get('/required')->assertRedirect('/sign-in?next=%2Frequired');
        $this->get('/authenticated')->assertRedirect('/sign-in?next=%2Fauthenticated');
        $this->get('/sign-in')->assertStatus(500);
    }
}
