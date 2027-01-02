<?php

declare(strict_types=1);

namespace Zitadel\Auth\Laravel\Tests\Auth;

use Illuminate\Http\Request;
use Orchestra\Testbench\TestCase;
use Zitadel\Auth\Dialect\ZitadelPrincipal;
use Zitadel\Auth\Dialect\ZitadelPrincipalKind;
use Zitadel\Auth\Identifier\ZitadelUserId;
use Zitadel\Auth\Jose\ZitadelClaims;
use Zitadel\Auth\Laravel\Auth\ZitadelSessionGuard;
use Zitadel\Auth\Laravel\Auth\ZitadelUser;
use Zitadel\Auth\Laravel\Auth\ZitadelUserResolverInterface;
use Zitadel\Auth\Laravel\Testing\InteractsWithZitadel;
use Zitadel\Auth\Laravel\ZitadelRequestAdapter;
use Zitadel\Auth\Laravel\ZitadelServiceProvider;
use Zitadel\Auth\ZitadelAuth;

final class ZitadelSessionGuardTest extends TestCase
{
    use InteractsWithZitadel;

    #[\Override]
    protected function getPackageProviders($app): array
    {
        return [ZitadelServiceProvider::class];
    }

    public function testKnowsTheUserOfTheSessionWithoutTheMiddleware(): void
    {
        $guard = $this->guardFor($this->signedIn());

        self::assertTrue($guard->check());
        self::assertFalse($guard->guest());
        self::assertSame('ada', $guard->id());
        self::assertInstanceOf(ZitadelUser::class, $guard->user());
        self::assertTrue($guard->hasUser());

        // The browser adds the cookie by itself, so a write from another site has no user.
        $write = $this->signedIn();
        $write->setMethod('POST');
        $write->headers->set('Sec-Fetch-Site', 'cross-site');
        self::assertTrue($this->guardFor($write)->guest());
    }

    public function testKnowsNoUserWithoutASession(): void
    {
        $this->signedIn();
        $guard = $this->guardFor(Request::create('/'));

        self::assertTrue($guard->guest());
        self::assertNull($guard->id());
        self::assertFalse($guard->hasUser());
    }

    public function testForgetsTheUserWithTheNextRequest(): void
    {
        $guard = $this->guardFor($this->signedIn());
        self::assertTrue($guard->check());

        $guard->setRequest(Request::create('/'));

        self::assertNull($guard->user());
    }

    public function testKeepsAUserThatWasSet(): void
    {
        $this->signedIn();
        $guard = $this->guardFor(Request::create('/'));
        $user = $this->guardFor($this->signedIn())->user();
        self::assertNotNull($user);

        $guard->setUser($user);

        self::assertSame($user, $guard->user());
    }

    public function testNeverChecksAPassword(): void
    {
        $guard = $this->guardFor($this->signedIn());

        self::assertFalse($guard->validate(['email' => 'ada@example.com', 'password' => 'secret']));
    }

    public function testKnowsNoUserWithoutWebLogin(): void
    {
        config()->set('zitadel.issuer', 'https://issuer.example.com');
        config()->set('zitadel.client_id', 'api');

        self::assertNull($this->guardFor(Request::create('/'))->user());
    }

    /** A request that carries the session cookie of `ada`. */
    public function testABadTokenIsNotReplacedByTheCookie(): void
    {
        $request = $this->signedIn();
        $request->headers->set('Authorization', 'Bearer nonsense');
        $guard = $this->guardFor($request);

        self::assertTrue($guard->guest());
        self::assertNull($guard->id());
    }

    private function signedIn(): Request
    {
        $this->actingAsZitadel('ada');

        return Request::create('/', cookies: $this->unencryptedCookies);
    }

    private function guardFor(Request $request): ZitadelSessionGuard
    {
        return new ZitadelSessionGuard(
            app(ZitadelAuth::class),
            app(ZitadelUserResolverInterface::class),
            app(ZitadelRequestAdapter::class),
            $request,
        );
    }

    public function testGivesTheCallerThatAGuardPassedLater(): void
    {
        $request = $this->signedIn();
        $guard = $this->guardFor($request);
        self::assertSame('ada', $guard->id());

        $request->attributes->set(ZitadelPrincipal::class, new ZitadelPrincipal(ZitadelPrincipalKind::User, new ZitadelUserId('mallory'), new ZitadelClaims([])));

        self::assertSame('mallory', $guard->id());
    }
}
