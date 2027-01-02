<?php

declare(strict_types=1);

namespace Zitadel\Auth\Laravel\Tests\Http\Middleware;

use GuzzleHttp\Psr7\HttpFactory;
use GuzzleHttp\Psr7\Response as PsrResponse;
use Illuminate\Cookie\Middleware\EncryptCookies;
use Illuminate\Http\Request;
use Illuminate\Support\Facades\Route;
use Orchestra\Testbench\TestCase;
use Psr\Http\Message\RequestInterface;
use Symfony\Component\HttpFoundation\Response;
use Zitadel\Auth\Credential\ZitadelSecret;
use Zitadel\Auth\Dialect\ZitadelPrincipal;
use Zitadel\Auth\Failure\ZitadelStoreUnavailableException;
use Zitadel\Auth\Identifier\ZitadelProjectId;
use Zitadel\Auth\Laravel\Http\Middleware\ZitadelRequire;
use Zitadel\Auth\Laravel\Testing\InteractsWithZitadel;
use Zitadel\Auth\Laravel\ZitadelServiceProvider;
use Zitadel\Auth\Port\ZitadelHttpClient;
use Zitadel\Auth\Session\ZitadelHostedSession;
use Zitadel\Auth\Session\ZitadelUserSession;
use Zitadel\Auth\Session\ZitadelUserSessionSourceInterface;
use Zitadel\Auth\Testkit\ZitadelFixedClock;
use Zitadel\Auth\Testkit\ZitadelScriptedTransport;
use Zitadel\Auth\ZitadelAuth;
use Zitadel\Auth\ZitadelAuthOptions;

final class ZitadelSessionMiddlewareTest extends TestCase
{
    use InteractsWithZitadel;

    #[\Override]
    protected function getPackageProviders($app): array
    {
        return [ZitadelServiceProvider::class];
    }

    #[\Override]
    protected function defineEnvironment($app): void
    {
        config()->set('app.key', 'base64:' . base64_encode(str_repeat('k', 32)));
    }

    #[\Override]
    protected function defineRoutes($router): void
    {
        Route::get('/who', static function (Request $request): string {
            $principal = $request->attributes->get(ZitadelPrincipal::class);

            return $principal instanceof ZitadelPrincipal ? $principal->id->value : 'guest';
        });
        Route::get('/end', static fn(): Response => response('ended')->withoutCookie('zitadel-session'));
        Route::get('/boom', static function (): never {
            throw new \RuntimeException('The application failed.');
        });
    }

    public function testResolvesNothingForARequestWithoutASessionCookie(): void
    {
        $this->get('/who')->assertSee('guest');

        self::assertFalse(app()->resolved(ZitadelAuth::class));
    }

    public function testGivesTheCallerToTheApplication(): void
    {
        $this->actingAsZitadel('ada')->get('/who')->assertSee('ada');
    }

    public function testWritesTheSlidSessionCookieWhenTheApplicationFails(): void
    {
        $this->later()->get('/boom')->assertStatus(500)->assertCookie('zitadel-session', encrypted: false);
    }

    public function testWritesTheSlidSessionCookie(): void
    {
        $this->later()->get('/who')->assertSee('ada')->assertCookie('zitadel-session', encrypted: false);
    }

    public function testLeavesACookieThatTheApplicationSetAsItIs(): void
    {
        $cookies = $this->later()->get('/end')->headers->getCookies();

        self::assertCount(1, $cookies);
        self::assertTrue($cookies[0]->isCleared());
    }

    public function testLeavesTheRoutesOfTheLibraryAlone(): void
    {
        $response = $this->later()->get('/auth/logout');

        $response->assertNotFound()->assertCookieMissing('zitadel-session');
    }

    public function testLogsOutOfAHostedSessionAsTheFirstRequest(): void
    {
        $factory = new HttpFactory();
        $server = new ZitadelScriptedTransport(static fn(RequestInterface $request): PsrResponse => new PsrResponse(200, [], (string) json_encode(
            str_ends_with($request->getUri()->getPath(), '/csrf')
                ? ['csrf_token' => 'c']
                : ['session_id' => 's', 'user_id' => 'ada', 'project_id' => 'p'],
        )));
        $hosted = new ZitadelHostedSession(
            new ZitadelProjectId('p'),
            new ZitadelSecret(str_repeat('p', 32)),
            ZitadelHttpClient::from($server, $factory),
            new ZitadelFixedClock(),
        );
        config()->set('zitadel', [
            'issuer' => 'https://issuer.example.com',
            'client_id' => 'app',
            'redirect_url' => 'http://localhost/auth/callback',
            'secret' => str_repeat('s', 32),
            'session_idle' => 3600,
            'session_max' => 7200,
        ]);
        app()->instance('zitadel.client', new ZitadelScriptedTransport(static fn(): PsrResponse => new PsrResponse(404)));
        app()->instance(ZitadelAuthOptions::class, new ZitadelAuthOptions(sessionSource: $hosted));

        $this->withUnencryptedCookie('zitadel_session_p', 'token')->post('/auth/logout')->assertStatus(303);

        self::assertContains('DELETE', array_map(static fn(RequestInterface $r): string => $r->getMethod(), $server->requests));
    }

    public function testAnswers503WhenTheStoreCannotBeUsed(): void
    {
        $source = self::createStub(ZitadelUserSessionSourceInterface::class);
        $source->method('load')->willThrowException(ZitadelStoreUnavailableException::because(new \RuntimeException()));
        $this->actingAsZitadel();
        app()->instance(ZitadelUserSessionSourceInterface::class, $source);
        app()->forgetInstance(ZitadelAuth::class);

        $this->get('/who')->assertServiceUnavailable()->assertHeader('Retry-After', '5');
    }

    public function testPassesOnWithoutWebLogin(): void
    {
        config()->set('zitadel.issuer', 'https://issuer.example.com');
        config()->set('zitadel.client_id', 'api');

        $this->withUnencryptedCookie('zitadel-session', 'x')->get('/who')->assertSee('guest');
    }

    public function testPutsNoSessionOnARequestWithABrokenCookie(): void
    {
        $this->actingAsZitadel();

        $this->withUnencryptedCookie('zitadel-session', 'broken')->get('/who')->assertSee('guest');
        self::assertNull(request()->attributes->get(ZitadelUserSession::class));
    }

    /**
     * The next request comes two minutes after the login, when the idle limit slides.
     */
    private function later(): self
    {
        $clock = new ZitadelFixedClock(time());
        app()->instance(ZitadelAuthOptions::class, new ZitadelAuthOptions(clock: $clock));
        $this->actingAsZitadel('ada');
        $clock->advance(120);

        return $this;
    }

    public function testAsksOnceAndKeepsTheCookieWhenZitadelFails(): void
    {
        $server = $this->hostedServer(500);
        Route::get('/public', static fn(): string => 'public')->middleware('web');
        Route::get('/guarded', static fn(): string => 'guarded')->middleware(ZitadelRequire::login());

        $this->disableCookieEncryption()->withUnencryptedCookie('zitadel_session_abc', 'tok');
        $this->get('/public')->assertOk()->assertCookieMissing('zitadel_session_abc');
        self::assertCount(1, $server->requests);
        $this->get('/guarded')->assertStatus(503)->assertCookieMissing('zitadel_session_abc');
        self::assertCount(2, $server->requests);
    }

    public function testCopiesTheSharedCookieOfTheHostedMode(): void
    {
        $this->hostedServer();
        Route::get('/guarded', static fn(): string => 'guarded')->middleware(ZitadelRequire::login());

        $response = $this->disableCookieEncryption()->withUnencryptedCookie('zitadel_session', 'tok')->get('/guarded');

        $response->assertOk()->assertPlainCookie('zitadel_session_abc', 'tok');
        self::assertStringContainsString('no-store', (string) $response->headers->get('Cache-Control'));
        self::assertStringContainsString('private', (string) $response->headers->get('Cache-Control'));
    }

    private function hostedServer(int $status = 200): ZitadelScriptedTransport
    {
        config()->set('zitadel.url', 'https://id.example.com');
        config()->set('zitadel.project_id', 'abc');
        config()->set('zitadel.project_secret', 'secret');
        $server = new ZitadelScriptedTransport(static fn(): PsrResponse => new PsrResponse($status, [], (string) json_encode(
            ['session_id' => 's', 'project_id' => 'abc', 'user_id' => 'ada', 'csrf_token' => 'c'],
        )));
        app()->instance('zitadel.client', $server);
        // The settings were not there when the provider booted.
        EncryptCookies::except(['zitadel_session_abc', 'zitadel_session']);

        return $server;
    }
}
