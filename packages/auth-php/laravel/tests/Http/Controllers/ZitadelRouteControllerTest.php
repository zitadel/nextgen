<?php

declare(strict_types=1);

namespace Zitadel\Auth\Laravel\Tests\Http\Controllers;

use GuzzleHttp\Psr7\HttpFactory;
use Illuminate\Auth\Events\Login;
use Illuminate\Auth\Events\Logout;
use Illuminate\Support\Facades\Event;
use Illuminate\Testing\TestResponse;
use Orchestra\Testbench\TestCase;
use Symfony\Component\HttpFoundation\Response;
use Zitadel\Auth\Dialect\ZitadelPrincipal;
use Zitadel\Auth\Laravel\Auth\ZitadelUserResolverInterface;
use Zitadel\Auth\Laravel\ZitadelServiceProvider;
use Zitadel\Auth\Testkit\ZitadelFakeIssuer;

final class ZitadelRouteControllerTest extends TestCase
{
    private ZitadelFakeIssuer $issuer;

    #[\Override]
    protected function getPackageProviders($app): array
    {
        return [ZitadelServiceProvider::class];
    }

    #[\Override]
    protected function defineEnvironment($app): void
    {
        config()->set('app.key', 'base64:' . base64_encode(str_repeat('k', 32)));
        config()->set('zitadel', [
            'issuer' => 'https://issuer.example.com',
            'client_id' => 'app',
            'redirect_url' => 'http://localhost/auth/callback',
            'secret' => str_repeat('s', 32),
            'session_idle' => 3600,
            'session_max' => 7200,
        ]);
        $factory = new HttpFactory();
        $this->issuer = new ZitadelFakeIssuer($factory, $factory);
        app()->instance('zitadel.client', $this->issuer);
    }

    public function testStartsALoginAtTheServer(): void
    {
        $response = $this->get('/auth/login');

        $response->assertStatus(302)->assertCookie('zitadel-attempt', encrypted: false);
        self::assertStringStartsWith('https://issuer.example.com/authorize?', (string) $response->headers->get('Location'));
    }

    public function testFinishesALoginAndTellsLaravel(): void
    {
        Event::fake([Login::class]);

        $this->login()->assertRedirect('/orders')->assertCookie('zitadel-session', encrypted: false);

        Event::assertDispatched(Login::class, static fn(Login $event): bool => $event->user->getAuthIdentifier() === 'ada');
    }

    public function testEndsTheSessionAndTellsLaravel(): void
    {
        $this->keep($this->login());
        Event::fake([Logout::class]);

        $response = $this->post('/auth/logout');

        $response->assertStatus(303)->assertCookieExpired('zitadel-session');
        Event::assertDispatched(Logout::class, static fn(Logout $event): bool => $event->user->getAuthIdentifier() === 'ada');
    }

    public function testLogsOutAlsoWhenTheResolverRefusesTheUser(): void
    {
        $this->keep($this->login());
        app()->instance(ZitadelUserResolverInterface::class, new class implements ZitadelUserResolverInterface {
            #[\Override]
            public function resolve(ZitadelPrincipal $principal): never
            {
                throw new \RuntimeException('The user was removed.');
            }
        });

        $this->post('/auth/logout')->assertStatus(303)->assertCookieExpired('zitadel-session');
    }

    public function testTellsNothingWhenNoSessionEnds(): void
    {
        Event::fake([Logout::class]);

        $this->post('/auth/logout')->assertStatus(303);

        Event::assertNotDispatched(Logout::class);
    }

    public function testAnswersWithTheStatusOfTheLibrary(): void
    {
        $this->get('/auth/callback?code=c&state=forged')->assertBadRequest();
        $this->get('/auth/logout')->assertStatus(405)->assertHeader('Allow', 'POST');
        $this->post('/auth/backchannel-logout')->assertNotFound();
        $this->get('/__nextgen/api/v1/users')->assertNotFound();
    }

    /** @return TestResponse<Response> */
    private function login(): TestResponse
    {
        $start = $this->get('/auth/login?return_to=/orders');
        parse_str((string) parse_url((string) $start->headers->get('Location'), PHP_URL_QUERY), $query);
        $now = time();
        $this->issuer->answer('/token', [
            'access_token' => 'access',
            'token_type' => 'Bearer',
            'expires_in' => 3600,
            'id_token' => $this->issuer->sign(['aud' => 'app', 'sub' => 'ada', 'nonce' => $query['nonce'] ?? null], $now, 'JWT'),
        ]);
        $this->keep($start);
        $state = $query['state'] ?? null;

        return $this->get('/auth/callback?' . http_build_query(['code' => 'c', 'state' => $state]));
    }

    /** @param TestResponse<Response> $response */
    private function keep(TestResponse $response): void
    {
        foreach ($response->headers->getCookies() as $cookie) {
            $this->withUnencryptedCookie($cookie->getName(), (string) $cookie->getValue());
        }
    }
}
