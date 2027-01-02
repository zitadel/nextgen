<?php

declare(strict_types=1);

namespace Zitadel\Auth\Laravel\Tests\Http\Middleware;

use GuzzleHttp\Psr7\HttpFactory;
use GuzzleHttp\Psr7\Request as PsrRequest;
use Illuminate\Contracts\Auth\Authenticatable;
use Illuminate\Http\Request;
use Illuminate\Support\Facades\Auth;
use Illuminate\Support\Facades\Gate;
use Illuminate\Support\Facades\Route;
use Orchestra\Testbench\TestCase;
use PHPUnit\Framework\Attributes\DataProvider;
use Psr\Http\Message\ServerRequestInterface;
use Zitadel\Auth\Authorize\ZitadelAssurance;
use Zitadel\Auth\Credential\ZitadelAccessToken;
use Zitadel\Auth\Credential\ZitadelSealer;
use Zitadel\Auth\Credential\ZitadelSecret;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Guard\ZitadelGuardInterface;
use Zitadel\Auth\Guard\ZitadelProceed;
use Zitadel\Auth\Laravel\Http\Middleware\ZitadelRequire;
use Zitadel\Auth\Laravel\Testing\InteractsWithZitadel;
use Zitadel\Auth\Laravel\Tests\DpopKeys;
use Zitadel\Auth\Laravel\ZitadelServiceProvider;
use Zitadel\Auth\Permission\ZitadelAnswer;
use Zitadel\Auth\Permission\ZitadelDeciderInterface;
use Zitadel\Auth\Permission\ZitadelQuestion;
use Zitadel\Auth\Port\ZitadelHttpClient;
use Zitadel\Auth\Port\ZitadelMemoryCache;
use Zitadel\Auth\Proof\ZitadelDPoPChecker;
use Zitadel\Auth\Proof\ZitadelDPoPSender;
use Zitadel\Auth\Proof\ZitadelReplayGuard;
use Zitadel\Auth\Testkit\ZitadelFakeIssuer;
use Zitadel\Auth\Testkit\ZitadelFixedClock;
use Zitadel\Auth\ZitadelAuth;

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
        Route::get('/signed-out', $ok)->middleware(ZitadelRequire::signedOut('/'));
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
        yield 'a login without a second factor' => ['/mfa', 401];
        yield 'a login of long ago' => ['/recent', 401];
        yield 'no actor' => ['/self', 200];
        yield 'a session at an API' => ['/reject', 200];
    }

    #[DataProvider('answers')]
    public function testAppliesTheGuardToTheCaller(string $path, int $status): void
    {
        $this->actingAsZitadel('ada', ['admin'], ['urn:orders,read'], 'acme')->get($path)->assertStatus($status);
    }

    /** @return iterable<string, array{string, string, int}> */
    public static function guarded(): iterable
    {
        yield '/login' => ['POST', '/login', 401];
        // The login runs first. A GET that is no page load gets the challenge, not the login page.
        foreach (['/role', '/scope', '/mfa', '/self'] as $path) {
            yield $path => ['GET', $path, 401];
        }
        yield '/reject' => ['GET', '/reject', 401];
    }

    public function testLetsASignedOutVisitorThroughASignedOutPage(): void
    {
        $this->get('/signed-out')->assertOk()->assertContent('ok');
    }

    #[DataProvider('guarded')]
    public function testRefusesACallerWithoutASession(string $method, string $path, int $status): void
    {
        $this->actingAsZitadel();
        $this->unencryptedCookies = [];

        $this->call($method, $path, server: ['HTTP_ACCEPT' => 'application/json'])->assertStatus($status);
    }

    public function testSendsABrowserToTheLogin(): void
    {
        $this->actingAsZitadel();
        $this->unencryptedCookies = [];

        $this->get('/login', ['Accept' => 'text/html'])->assertRedirect('/auth/login?return_to=%2Flogin');
        // The role, scope and actor checks have the login in front of them.
        foreach (['/role', '/scope', '/self'] as $path) {
            $this->get($path, ['Accept' => 'text/html'])->assertRedirect('/auth/login?return_to=' . rawurlencode($path));
        }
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

        $this->get('/required', ['Accept' => 'text/html'])->assertRedirect('/sign-in?next=%2Frequired');
        $this->get('/authenticated', ['Accept' => 'text/html'])->assertRedirect('/sign-in?next=%2Fauthenticated');
        $this->get('/sign-in')->assertStatus(500);
    }

    public function testAProtectedApiChecksDPoP(): void
    {
        $url = 'http://localhost/api';
        $issuer = new ZitadelFakeIssuer(new HttpFactory(), new HttpFactory());
        $factory = new HttpFactory();
        $auth = new ZitadelAuth($issuer->config(), ZitadelHttpClient::from($issuer, $factory), new ZitadelMemoryCache());
        $sealer = new ZitadelSealer([new ZitadelSecret(str_repeat('k', 32))]);
        $clock = new ZitadelFixedClock(time());
        app()->instance(ZitadelAuth::class, $auth);
        app()->instance('checker', new ZitadelDPoPChecker(
            new ZitadelReplayGuard(new ZitadelMemoryCache()),
            $clock,
            window: new \DateInterval('PT60S'),
            nonce: $sealer,
            allowBearer: true,
        ));
        config()->set('zitadel.resources.orders', ['url' => $url, 'proofs' => ['checker']]);
        Route::get('/api', static fn(): string => 'ok')->middleware(ZitadelRequire::api('orders'));
        $sender = new ZitadelDPoPSender(DpopKeys::es256(), $clock);
        $now = $clock->now()->getTimestamp();
        $token = new ZitadelAccessToken($issuer->sign([
            'sub' => 'ada',
            'aud' => [$url],
            'client_id' => 'app',
            'auth_time' => $now,
            'cnf' => ['jkt' => $sender->thumbprint],
        ], $now));
        $proven = $sender->prove(new PsrRequest('GET', $url), $token, $sealer->seal('dpop-nonce', (string) ($now - 45)));

        $passed = $this->get('/api', ['Authorization' => $proven->getHeaderLine('Authorization'), 'DPoP' => $proven->getHeaderLine('DPoP')]);
        $refused = $this->get('/api', ['Authorization' => 'Bearer a.b.c']);

        $passed->assertOk();
        self::assertNotNull($passed->headers->get('DPoP-Nonce'));
        $refused->assertUnauthorized();
        self::assertCount(2, $refused->headers->all('WWW-Authenticate'));
    }
}
