<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Guard;

use Nyholm\Psr7\ServerRequest;
use OpenTelemetry\API\Instrumentation\Configurator;
use OpenTelemetry\SDK\Trace\SpanDataInterface;
use OpenTelemetry\SDK\Trace\SpanExporter\InMemoryExporter;
use OpenTelemetry\SDK\Trace\SpanProcessor\SimpleSpanProcessor;
use OpenTelemetry\SDK\Trace\TracerProvider;
use PHPUnit\Framework\Attributes\DataProvider;
use Psr\Http\Message\ResponseInterface;
use Psr\Http\Message\ServerRequestInterface;
use Psr\Http\Server\MiddlewareInterface;
use Psr\Http\Server\RequestHandlerInterface;
use Zitadel\Auth\Authorize\ZitadelAssurance;
use Zitadel\Auth\Authorize\ZitadelAuthorizeAnswer;
use Zitadel\Auth\Authorize\ZitadelAuthorizeRequest;
use Zitadel\Auth\Authorize\ZitadelAuthorizeStepInterface;
use Zitadel\Auth\Config\ZitadelSignInOptions;
use Zitadel\Auth\Credential\ZitadelAccessToken;
use Zitadel\Auth\Dialect\ZitadelExpectation;
use Zitadel\Auth\Dialect\ZitadelPrincipal;
use Zitadel\Auth\Dialect\ZitadelPrincipalKind;
use Zitadel\Auth\Dialect\ZitadelTokenVerifierInterface;
use Zitadel\Auth\Dialect\ZitadelV4Dialect;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Failure\ZitadelErrorCode;
use Zitadel\Auth\Failure\ZitadelServerUnavailableException;
use Zitadel\Auth\Guard\ZitadelAllGuards;
use Zitadel\Auth\Guard\ZitadelGuardInterface;
use Zitadel\Auth\Guard\ZitadelGuardMiddleware;
use Zitadel\Auth\Guard\ZitadelGuards;
use Zitadel\Auth\Guard\ZitadelLoginGuard;
use Zitadel\Auth\Guard\ZitadelPermissionGuard;
use Zitadel\Auth\Guard\ZitadelProceed;
use Zitadel\Auth\Guard\ZitadelRefuse;
use Zitadel\Auth\Guard\ZitadelRejectGuard;
use Zitadel\Auth\Identifier\ZitadelAudience;
use Zitadel\Auth\Identifier\ZitadelResourceUrl;
use Zitadel\Auth\Identifier\ZitadelRole;
use Zitadel\Auth\Identifier\ZitadelScope;
use Zitadel\Auth\Identifier\ZitadelTeamId;
use Zitadel\Auth\Identifier\ZitadelUserId;
use Zitadel\Auth\Internal\SessionOwner;
use Zitadel\Auth\Jose\ZitadelClaims;
use Zitadel\Auth\Login\ZitadelRedirect;
use Zitadel\Auth\Permission\ZitadelAction;
use Zitadel\Auth\Permission\ZitadelAnswer;
use Zitadel\Auth\Permission\ZitadelDeciderInterface;
use Zitadel\Auth\Permission\ZitadelObjectRef;
use Zitadel\Auth\Permission\ZitadelScopeDecider;
use Zitadel\Auth\Proof\ZitadelDPoPChecker;
use Zitadel\Auth\Proof\ZitadelDPoPSender;
use Zitadel\Auth\Proof\ZitadelReplayGuard;
use Zitadel\Auth\Session\ZitadelCookie;
use Zitadel\Auth\Session\ZitadelUserSession;
use Zitadel\Auth\Testkit\ZitadelFakeUser;
use Zitadel\Auth\Testkit\ZitadelFixedClock;
use Zitadel\Auth\Tests\AuthTestCase;
use Zitadel\Auth\Tests\DpopKeys;
use Zitadel\Auth\Tests\HostedFixture;
use Zitadel\Auth\ZitadelAuth;
use Zitadel\Auth\ZitadelAuthOptions;

final class GuardsTest extends AuthTestCase
{
    use HostedFixture;

    /** @param \Closure(self): void $case */
    #[DataProvider('builtInGuardsCases')]
    public function testBuiltInGuards(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure(self): void}> */
    public static function builtInGuardsCases(): iterable
    {
        yield 'login' => [static function (self $t): void {
            $guards = $t->auth()->guards;
            $login = $guards->login();
            $result = $login->decide($t->asAdmin());

            self::assertSame(299, $result instanceof ZitadelRefuse ? $result->status : 299);
        }];
        yield 'a session of another instance is not taken' => [static function (self $t): void {
            $owner = $t->auth();
            $login = $t->auth()->guards->login();
            $request = $t->asAdmin()->withMethod('POST');
            $session = $request->getAttribute(ZitadelUserSession::class);
            self::assertInstanceOf(ZitadelUserSession::class, $session);
            SessionOwner::keep($session, $owner->sessions);
            $result = $login->decide($request);

            self::assertSame(401, $result instanceof ZitadelRefuse ? $result->status : 299);
        }];
        yield 'no session' => [static function (self $t): void {
            $guards = $t->auth()->guards;
            $login = $guards->login();
            $result = $login->decide($t->request()->withMethod('POST'));

            self::assertSame(401, $result instanceof ZitadelRefuse ? $result->status : 299);
        }];
        yield 'role' => [static function (self $t): void {
            $guards = $t->auth()->guards;
            $login = $guards->login();
            $admin = $guards->role(new ZitadelRole('admin'), new ZitadelTeamId('acme'));
            $result = $guards->all($login, $admin)->decide($t->asAdmin());

            self::assertSame(299, $result instanceof ZitadelRefuse ? $result->status : 299);
        }];
        yield 'role elsewhere' => [static function (self $t): void {
            $guards = $t->auth()->guards;
            $login = $guards->login();
            $elsewhere = $guards->role(new ZitadelRole('admin'), new ZitadelTeamId('other'));
            $result = $guards->all($login, $elsewhere)->decide($t->asAdmin());

            self::assertSame(403, $result instanceof ZitadelRefuse ? $result->status : 299);
        }];
        yield 'reject' => [static function (self $t): void {
            $guards = $t->auth()->guards;
            $result = $guards->reject()->decide($t->asAdmin());

            self::assertSame(299, $result instanceof ZitadelRefuse ? $result->status : 299);
        }];
        yield 'reject no session' => [static function (self $t): void {
            $guards = $t->auth()->guards;
            $result = $guards->reject()->decide($t->request());

            self::assertSame(401, $result instanceof ZitadelRefuse ? $result->status : 299);
        }];
        yield 'step up' => [static function (self $t): void {
            $guards = $t->auth()->guards;
            $login = $guards->login();
            $result = $guards->all($login, $guards->stepUp(new ZitadelAssurance(mfa: true)))->decide($t->asAdmin('POST'));

            self::assertSame(401, $result instanceof ZitadelRefuse ? $result->status : 299);
        }];
        yield 'all' => [static function (self $t): void {
            $guards = $t->auth()->guards;
            $login = $guards->login();
            $admin = $guards->role(new ZitadelRole('admin'), new ZitadelTeamId('acme'));
            $result = $guards->all($login, $admin)->decide($t->asAdmin());

            self::assertSame(299, $result instanceof ZitadelRefuse ? $result->status : 299);
        }];
        yield 'all refuses' => [static function (self $t): void {
            $guards = $t->auth()->guards;
            $login = $guards->login();
            $elsewhere = $guards->role(new ZitadelRole('admin'), new ZitadelTeamId('other'));
            $result = $guards->all($login, $elsewhere)->decide($t->asAdmin());

            self::assertSame(403, $result instanceof ZitadelRefuse ? $result->status : 299);
        }];
        foreach ([
            'cross-site' => [['Sec-Fetch-Site' => 'cross-site'], 'POST', 403],
            'same-site' => [['Sec-Fetch-Site' => 'same-site'], 'DELETE', 403],
            'another origin' => [['Origin' => 'https://evil.test'], 'POST', 403],
            'an opaque origin' => [['Origin' => 'null'], 'PUT', 403],
            'same origin' => [['Sec-Fetch-Site' => 'same-origin'], 'POST', 299],
            'own origin' => [['Origin' => 'https://app.example.com'], 'POST', 299],
            'a read' => [['Sec-Fetch-Site' => 'cross-site', 'Accept' => 'text/html'], 'GET', 299],
            'a write that the user typed' => [['Sec-Fetch-Site' => 'none'], 'POST', 299],
            'a write without a browser' => [[], 'DELETE', 299],
        ] as $name => [$headers, $method, $status]) {
            yield 'a session and a request: ' . $name => [static function (self $t) use ($headers, $method, $status): void {
                $auth = $t->auth();
                $guards = $auth->guards;
                $request = $t->asAdmin($method)->withUri($t->factory->createUri('https://app.example.com/admin'));
                foreach ($headers as $header => $value) {
                    $request = $request->withHeader($header, $value);
                }
                $session = $request->getAttribute(ZitadelUserSession::class);
                self::assertInstanceOf(ZitadelUserSession::class, $session);
                // The session middleware leaves the caller on the request.
                $known = $request->withAttribute(ZitadelUserSession::class, $session)
                    ->withAttribute(ZitadelPrincipal::class, $session->principal(new ZitadelV4Dialect()));
                $checks = [
                    [$guards->login(), $request],
                    [$guards->reject(), $request],
                    [$guards->role(new ZitadelRole('admin'), new ZitadelTeamId('acme')), $known],
                    [$guards->noActor(), $known],
                ];
                if ($method !== 'GET') {
                    $checks[] = [$guards->signedOut(), $request->withUri($request->getUri()->withQuery('flow_purpose=reauth'))];
                }
                foreach ($checks as [$guard, $asked]) {
                    $result = $guard->decide($asked);
                    self::assertSame($status, $result instanceof ZitadelRefuse ? $result->status : 299, $guard::class);
                }
                $stepUp = $guards->stepUp(new ZitadelAssurance(mfa: true))->decide($known);
                // A read with a weak login goes to a new one.
                self::assertSame($status === 403 ? 403 : ($method === 'GET' ? 299 : 401), $stepUp instanceof ZitadelRefuse ? $stepUp->status : 299);
            }];
        }
        yield 'a token caller is not the user of the cookie' => [static function (self $t): void {
            $auth = $t->auth();
            $expectation = new ZitadelExpectation($t->issuer->issuer, [new ZitadelAudience('https://api.test')], 'at+jwt');
            $reject = $auth->guards->reject([ZitadelPrincipalKind::User], $expectation);
            $token = $t->issuer->sign(['aud' => 'https://api.test', 'sub' => 'bob', 'auth_time' => 1], $t->clock->now()->getTimestamp());
            $request = $t->asAdmin('POST')->withHeader('Sec-Fetch-Site', 'cross-site')->withHeader('Authorization', 'Bearer ' . $token);
            self::assertInstanceOf(ZitadelUserSession::class, $request->getAttribute(ZitadelUserSession::class));
            $result = $auth->guards->all($reject, $auth->guards->noActor())->decide($request);

            self::assertInstanceOf(ZitadelProceed::class, $result, $result instanceof ZitadelRefuse ? $result->errorCode->value : '');
            self::assertNull($result->session);
            $handler = new class implements RequestHandlerInterface {
                public ?ServerRequestInterface $request = null;

                #[\Override]
                public function handle(ServerRequestInterface $request): ResponseInterface
                {
                    $this->request = $request;

                    return new \Nyholm\Psr7\Response();
                }
            };
            $auth->guards->middleware($reject)->process($request, $handler);

            self::assertNull($handler->request?->getAttribute(ZitadelUserSession::class));
        }];
        yield 'a refusal keeps the cookies of the session' => [static function (self $t): void {
            $auth = $t->hostedAuth();
            $expectation = new ZitadelExpectation($t->issuer->issuer, [new ZitadelAudience('https://api.test')], 'at+jwt');
            $guard = $auth->guards->reject([ZitadelPrincipalKind::Service], $expectation);
            $result = $guard->decide($t->browse('GET', '/a', [self::SHARED => 'live']));

            self::assertInstanceOf(ZitadelRefuse::class, $result);
            self::assertSame(403, $result->status);
            self::assertNotSame([], $result->cookies);
        }];
        yield 'a guard for tokens takes no session' => [static function (self $t): void {
            $auth = $t->auth();
            $expectation = new ZitadelExpectation($t->issuer->issuer, [new ZitadelAudience('https://api.test')], 'at+jwt');
            $guard = new ZitadelRejectGuard($t->issuerVerifier($auth), expectation: $expectation);
            $result = $guard->decide($t->asAdmin()->withoutHeader('Authorization'));

            self::assertSame(401, $result instanceof ZitadelRefuse ? $result->status : 299);
        }];
        yield 'a permission guard asks for the login first' => [static function (self $t): void {
            $guards = $t->auth()->guards;
            $page = $t->request()->withHeader('Accept', 'text/html');
            foreach ([$guards->role(new ZitadelRole('admin')), $guards->noActor(), $guards->stepUp(new ZitadelAssurance(mfa: true))] as $guard) {
                self::assertInstanceOf(ZitadelRedirect::class, $guard->decide($page));
            }
        }];
        yield 'a permission guard answers a page load without a challenge' => [static function (self $t): void {
            $guard = new ZitadelPermissionGuard(new \Zitadel\Auth\Permission\ZitadelRoleDecider(), new ZitadelRole('admin'));
            $result = $guard->decide($t->request()->withHeader('Accept', 'text/html'));

            self::assertInstanceOf(ZitadelRefuse::class, $result);
            self::assertSame([401, null], [$result->status, $result->challenge?->toHeader()]);
        }];
        yield 'a permission guard answers another request with the challenge' => [static function (self $t): void {
            $guard = new ZitadelPermissionGuard(new \Zitadel\Auth\Permission\ZitadelRoleDecider(), new ZitadelRole('admin'));
            $result = $guard->decide($t->request()->withHeader('Accept', 'application/json'));

            self::assertInstanceOf(ZitadelRefuse::class, $result);
            self::assertSame([401, 'Bearer'], [$result->status, $result->challenge?->toHeader()]);
        }];
        yield 'a hosted write behind a proxy passes the inner guard' => [static function (self $t): void {
            $sessions = self::createStub(\Zitadel\Auth\Session\ZitadelUserSessionSourceInterface::class);
            $guard = new \Zitadel\Auth\Guard\ZitadelActorGuard(null, new \Zitadel\Auth\Session\ZitadelSessions($sessions, null, $t->clock));
            $request = $t->request(method: 'POST')->withHeader('Host', 'app.example.com')->withHeader('Origin', 'https://app.example.com')
                ->withAttribute(ZitadelPrincipal::class, $t->recent())
                ->withAttribute(\Zitadel\Auth\Session\ZitadelUserSession::class, $t->logIn($t->auth())->session);

            self::assertInstanceOf(\Zitadel\Auth\Guard\ZitadelProceed::class, $guard->decide($request));
        }];
        yield 'the session names the caller' => [static function (self $t): void {
            $session = $t->logIn($t->auth(), ['acr' => 'silver', 'amr' => ['pwd'], 'auth_time' => 7, 'act' => ['sub' => 'eve']])->session;
            $principal = $session->principal(new \Zitadel\Auth\Dialect\ZitadelV4Dialect());

            self::assertSame('sid-1', $principal->claims->string('sid'));
            self::assertSame(['silver', 7, 'eve'], [$principal->acr, $principal->authTime, $principal->actor?->value]);
        }];
        yield 'a decider takes its own kind of question' => [static function (self $t): void {
            $t->expectException(ZitadelConfigInvalidException::class);
            new \Zitadel\Auth\Guard\ZitadelPermissionGuard(new \Zitadel\Auth\Permission\ZitadelRoleDecider(), new ZitadelScope('a'));
        }];
        yield 'no guard refuses' => [static function (self $t): void {
            $guards = $t->auth()->guards;

            self::assertInstanceOf(ZitadelRefuse::class, $guards->all()->decide($t->asAdmin()));
        }];
        yield 'step up names the factor' => [static function (self $t): void {
            $guards = $t->auth()->guards;
            $result = $guards->all($guards->login(), $guards->stepUp(new ZitadelAssurance(mfa: true)))->decide($t->asAdmin('POST'));

            self::assertInstanceOf(ZitadelRefuse::class, $result);
            self::assertSame('Bearer error="insufficient_user_authentication", acr_values="mfa"', $result->challenge?->toHeader());
        }];
        yield 'step up names the age' => [static function (self $t): void {
            $guards = $t->auth()->guards;
            $proceed = $guards->login()->decide($t->asAdmin());
            self::assertInstanceOf(ZitadelProceed::class, $proceed);
            $aged = $guards->stepUp(new ZitadelAssurance(mfa: true, maxAge: new \DateInterval('PT60S')))
                ->decide($t->asAdmin('POST')->withAttribute(ZitadelPrincipal::class, $proceed->principal));

            self::assertInstanceOf(ZitadelRefuse::class, $aged);
            self::assertSame('Bearer error="insufficient_user_authentication", acr_values="mfa", max_age=60', $aged->challenge?->toHeader());
        }];
        yield 'a recent login with two factors passes' => [static function (self $t): void {
            $guard = $t->auth()->guards->stepUp(new ZitadelAssurance(mfa: true, maxAge: new \DateInterval('PT60S')));

            self::assertInstanceOf(ZitadelProceed::class, $guard->decide($t->request()->withAttribute(ZitadelPrincipal::class, $t->recent())));
        }];
        yield 'one refusal among all refuses' => [static function (self $t): void {
            $guards = $t->auth()->guards;
            $result = $guards->all($guards->noActor(), $guards->all())->decide($t->request()->withAttribute(ZitadelPrincipal::class, $t->recent()));

            self::assertInstanceOf(ZitadelRefuse::class, $result);
        }];
        yield 'a browser goes to the login page' => [static function (self $t): void {
            $browser = $t->auth()->guards->login()->decide($t->request(path: '/orders?a=1')->withHeader('Accept', 'text/html'));

            self::assertInstanceOf(ZitadelRedirect::class, $browser);
            self::assertSame('/auth/login?return_to=%2Forders%3Fa%3D1', $browser->location->toString());
        }];
        yield 'step up sends a GET of a session to a new login' => [static function (self $t): void {
            $guards = $t->auth()->guards;
            $result = $guards->all($guards->login(), $guards->stepUp(new ZitadelAssurance(mfa: true)))->decide($t->asAdmin('GET')->withHeader('Accept', 'text/html'));

            self::assertInstanceOf(ZitadelRedirect::class, $result);
            self::assertStringContainsString('acr_values=mfa', $result->location->toString());
            self::assertNotSame([], $result->cookies);
        }];
        yield 'step up sends a HEAD of a session to a new login' => [static function (self $t): void {
            $guards = $t->auth()->guards;
            $result = $guards->all($guards->login(), $guards->stepUp(new ZitadelAssurance(mfa: true)))->decide($t->asAdmin('HEAD')->withHeader('Accept', 'text/html'));

            self::assertInstanceOf(ZitadelRedirect::class, $result);
            self::assertStringContainsString('acr_values=mfa', $result->location->toString());
            self::assertNotSame([], $result->cookies);
        }];
        yield 'step up answers a GET of a session without Accept with the challenge' => [static function (self $t): void {
            $guards = $t->auth()->guards;
            $result = $guards->all($guards->login(), $guards->stepUp(new ZitadelAssurance(mfa: true)))->decide($t->asAdmin('GET'));

            self::assertInstanceOf(ZitadelRefuse::class, $result);
            self::assertSame('Bearer error="insufficient_user_authentication", acr_values="mfa"', $result->challenge?->toHeader());
        }];
        yield 'step up keeps the cookies of an earlier guard' => [static function (self $t): void {
            $guards = $t->auth()->guards;
            $earlier = new class implements ZitadelGuardInterface {
                #[\Override]
                public function decide(ServerRequestInterface $request): ZitadelProceed
                {
                    return new ZitadelProceed(cookies: [new ZitadelCookie('kept', 'yes', 60)]);
                }
            };
            $result = $guards->all($guards->login(), $earlier, $guards->stepUp(new ZitadelAssurance(mfa: true)))->decide($t->asAdmin()->withHeader('Accept', 'text/html'));

            self::assertInstanceOf(ZitadelRedirect::class, $result);
            self::assertContains('kept', array_column($result->cookies, 'name'));
        }];
        yield 'a GET without Accept gets 401 with a challenge, not the login page' => [static function (self $t): void {
            $result = $t->auth()->guards->login()->decide($t->request(path: '/orders'));

            self::assertInstanceOf(ZitadelRefuse::class, $result);
            self::assertSame([401, 'Bearer'], [$result->status, $result->challenge?->toHeader()]);
        }];
        yield 'a GET for JSON gets 401 with a challenge, not the login page' => [static function (self $t): void {
            $result = $t->auth()->guards->login()->decide($t->request(path: '/orders')->withHeader('Accept', 'application/json'));

            self::assertInstanceOf(ZitadelRefuse::class, $result);
            self::assertSame([401, 'Bearer'], [$result->status, $result->challenge?->toHeader()]);
        }];
        yield 'a GET with a token gets 401, not the login page' => [static function (self $t): void {
            $result = $t->auth()->guards->login()->decide($t->request(path: '/orders')->withHeader('Accept', 'text/html')->withHeader('Authorization', 'Bearer x'));

            self::assertInstanceOf(ZitadelRefuse::class, $result);
            self::assertSame(401, $result->status);
        }];
        yield 'a HEAD goes to the login page' => [static function (self $t): void {
            $result = $t->auth()->guards->login()->decide($t->request(path: '/orders')->withMethod('HEAD')->withHeader('Accept', 'text/html'));

            self::assertInstanceOf(ZitadelRedirect::class, $result);
        }];
        yield 'a POST gets no login page' => [static function (self $t): void {
            $result = $t->auth()->guards->login()->decide($t->request(path: '/orders')->withMethod('POST')->withHeader('Accept', 'text/html'));

            self::assertSame(401, $result instanceof ZitadelRefuse ? $result->status : 299);
        }];
        yield 'step up with a configuration that is wrong answers 500' => [static function (self $t): void {
            $step = new readonly class (new ZitadelConfigInvalidException('authorizeSteps', 'broken')) implements ZitadelAuthorizeStepInterface {
                public function __construct(private \RuntimeException $failure) {}

                #[\Override]
                public function prepare(ZitadelAuthorizeRequest $request): ZitadelAuthorizeRequest
                {
                    throw $this->failure;
                }

                #[\Override]
                public function accept(ZitadelAuthorizeAnswer $answer): ZitadelAuthorizeAnswer
                {
                    return $answer;
                }
            };
            $guards = $t->auth(new ZitadelAuthOptions(clock: $t->clock, authorizeSteps: [$step]))->guards;
            $result = $guards->all($guards->login(), $guards->stepUp(new ZitadelAssurance(mfa: true)))->decide($t->asAdmin()->withHeader('Accept', 'text/html'));

            self::assertInstanceOf(ZitadelRefuse::class, $result);
            self::assertSame([500, ZitadelErrorCode::ConfigInvalid], [$result->status, $result->errorCode]);
        }];
        yield 'step up with a server that is down answers 503' => [static function (self $t): void {
            $step = new readonly class (new ZitadelServerUnavailableException('down')) implements ZitadelAuthorizeStepInterface {
                public function __construct(private \RuntimeException $failure) {}

                #[\Override]
                public function prepare(ZitadelAuthorizeRequest $request): ZitadelAuthorizeRequest
                {
                    throw $this->failure;
                }

                #[\Override]
                public function accept(ZitadelAuthorizeAnswer $answer): ZitadelAuthorizeAnswer
                {
                    return $answer;
                }
            };
            $guards = $t->auth(new ZitadelAuthOptions(clock: $t->clock, authorizeSteps: [$step]))->guards;
            $result = $guards->all($guards->login(), $guards->stepUp(new ZitadelAssurance(mfa: true)))->decide($t->asAdmin()->withHeader('Accept', 'text/html'));

            self::assertInstanceOf(ZitadelRefuse::class, $result);
            self::assertSame([503, ZitadelErrorCode::ServerUnavailable], [$result->status, $result->errorCode]);
        }];
        yield 'step up challenges a GET without a session' => [static function (self $t): void {
            $guard = $t->auth()->guards->stepUp(new ZitadelAssurance(mfa: true));
            $principal = new ZitadelPrincipal(ZitadelPrincipalKind::User, new ZitadelUserId('ada'), new ZitadelClaims([]));
            $result = $guard->decide($t->request()->withAttribute(ZitadelPrincipal::class, $principal));

            self::assertSame(401, $result instanceof ZitadelRefuse ? $result->status : 299);
        }];
        yield 'a session cookie logs in' => [static function (self $t): void {
            $auth = $t->auth();
            $session = $auth->guards->login()->decide($t->request($t->logIn($auth)->cookies));

            self::assertInstanceOf(ZitadelProceed::class, $session);
            self::assertSame('user-1', $session->principal?->id->value);
        }];
        yield 'the default guard is the login guard' => [static function (self $t): void {
            self::assertInstanceOf(ZitadelLoginGuard::class, $t->auth()->defaultGuard());
        }];
        yield 'a role without a name is refused' => [static function (self $t): void {
            $guards = $t->auth()->guards;
            $t->expectException(ZitadelConfigInvalidException::class);
            self::assertNotNull($guards->role(new ZitadelRole('')));
        }];
        yield 'an assurance that asks nothing is refused' => [static function (self $t): void {
            $guards = $t->auth()->guards;
            $t->expectException(ZitadelConfigInvalidException::class);
            $guards->stepUp(new ZitadelAssurance());
        }];
    }

    /** @param \Closure(self): void $case */
    #[DataProvider('actorGuardCases')]
    public function testActorGuard(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure(self): void}> */
    public static function actorGuardCases(): iterable
    {
        yield 'nobody acts' => [static function (self $t): void {
            $t->decidesOnTheActor(false, null, 299);
        }];
        yield 'acting' => [static function (self $t): void {
            $t->decidesOnTheActor(false, 'support', 403);
        }];
        yield 'allowed actor' => [static function (self $t): void {
            $t->decidesOnTheActor(true, 'support', 299);
        }];
        yield 'other actor' => [static function (self $t): void {
            $t->decidesOnTheActor(true, 'eve', 403);
        }];
        yield 'nobody is logged in' => [static function (self $t): void {
            self::assertInstanceOf(ZitadelRedirect::class, $t->auth()->guards->noActor()->decide($t->request()->withHeader('Accept', 'text/html')));
        }];
    }

    private function decidesOnTheActor(bool $withSupport, ?string $actor, int $status): void
    {
        $allowed = $withSupport ? static fn(ZitadelUserId $id): bool => $id->value === 'support' : null;
        $principal = new ZitadelPrincipal(
            ZitadelPrincipalKind::User,
            new ZitadelUserId('ada'),
            new ZitadelClaims([]),
            actor: $actor === null ? null : new ZitadelUserId($actor),
        );
        $result = $this->auth()->guards->noActor($allowed)->decide($this->request()->withAttribute(ZitadelPrincipal::class, $principal));

        self::assertSame($status, $result instanceof ZitadelRefuse ? $result->status : 299);
    }

    public function testARefusalWithoutACauseIsRecorded(): void
    {
        $exporter = new InMemoryExporter();
        $provider = new TracerProvider(new SimpleSpanProcessor($exporter));
        $scope = Configurator::create()->withTracerProvider($provider)->activate();
        try {
            $guards = $this->auth()->guards;
            $request = $this->ada()->request($this->factory, 'GET', '/')->withoutHeader('Authorization');
            $guard = $guards->all($guards->login(), $guards->role(new ZitadelRole('owner')));
            $handler = self::createStub(RequestHandlerInterface::class);
            new ZitadelGuardMiddleware($guard, $this->http())->process($request, $handler);
        } finally {
            $scope->detach();
        }
        $codes = [];
        foreach ($exporter->getSpans() as $span) {
            self::assertInstanceOf(SpanDataInterface::class, $span);
            if ($span->getName() === \Zitadel\Auth\Telemetry\ZitadelAttributes::SPAN_GUARD_DECIDE) {
                $codes[] = $span->getAttributes()->get(\Zitadel\Auth\Telemetry\ZitadelAttributes::ERROR_CODE);
            }
        }

        self::assertSame(['permission_missing'], $codes);
    }

    /** @return iterable<string, array{?ZitadelDeciderInterface, ZitadelScope|ZitadelAction, ?ZitadelObjectRef, int}> */
    public static function permissions(): iterable
    {
        $edit = new ZitadelAction('edit');
        yield 'scope' => [null, new ZitadelScope('orders:read'), null, 299];
        yield 'missing scope' => [null, new ZitadelScope('admin'), null, 403];
        yield 'action allowed' => [self::decides(true), $edit, null, 299];
        yield 'action refused' => [self::decides(false), $edit, null, 403];
        yield 'decider down' => [self::decides(new ZitadelServerUnavailableException('down')), $edit, null, 503];
        yield 'decider broken' => [self::decides(new \RuntimeException('boom')), $edit, null, 403];
        yield 'object allowed' => [self::decides(true), $edit, new ZitadelObjectRef('order', '1'), 299];
    }

    #[DataProvider('permissions')]
    public function testPermissionGuard(
        ?ZitadelDeciderInterface $decider,
        ZitadelScope|ZitadelAction $subject,
        ?ZitadelObjectRef $object,
        int $status,
    ): void {
        $guards = $this->auth(new ZitadelAuthOptions(clock: $this->clock, decider: $decider))->guards;
        $permission = $subject instanceof ZitadelScope ? $guards->scope($subject) : $guards->can($subject, $object);
        $ada = $this->ada()->withScope(new ZitadelScope('orders:read'))->inTeam(new ZitadelTeamId('acme'));
        $result = $guards->all($guards->login(), $permission)->decide($ada->request($this->factory, 'GET', '/')->withoutHeader('Authorization'));

        self::assertSame($status, $result instanceof ZitadelRefuse ? $result->status : 299);
        if ($result instanceof ZitadelRefuse && $subject instanceof ZitadelScope) {
            self::assertSame('Bearer error="insufficient_scope", scope="admin"', $result->challenge?->toHeader());
        }
        if ($decider === null) {
            $this->expectException(ZitadelConfigInvalidException::class);
            $guards->can(new ZitadelAction('edit'), new ZitadelObjectRef('order', '1'));
        }
    }

    /** A role belongs to a team. Without an active team, no role counts. */
    public function testARoleGuardNeedsATeam(): void
    {
        $guards = $this->auth()->guards;
        $ada = $this->ada()->withRole(new ZitadelRole('admin'));
        $result = $guards->all($guards->login(), $guards->role(new ZitadelRole('admin')))
            ->decide($ada->request($this->factory, 'GET', '/')->withoutHeader('Authorization'));

        self::assertInstanceOf(ZitadelRefuse::class, $result);
        self::assertSame(403, $result->status);
    }

    private function issuerVerifier(ZitadelAuth $auth): ZitadelTokenVerifierInterface
    {
        return $auth->verifiers->local();
    }

    private function asAdmin(string $method = 'GET'): ServerRequestInterface
    {
        return $this->ada()->inTeam(new ZitadelTeamId('acme'))->withRole(new ZitadelRole('admin'))->request($this->factory, $method, '/admin')
            ->withoutHeader('Authorization');
    }

    /** A login with two factors, ten seconds ago. */
    private function recent(): ZitadelPrincipal
    {
        return new ZitadelPrincipal(
            ZitadelPrincipalKind::User,
            new ZitadelUserId('ada'),
            new ZitadelClaims([]),
            amr: ['mfa'],
            authTime: $this->clock->now()->getTimestamp() - 10,
        );
    }

    private function ada(): ZitadelFakeUser
    {
        return $this->issuer->user('ada');
    }

    private static function decides(bool|\Throwable $answer): ZitadelDeciderInterface
    {
        return new readonly class ($answer) implements ZitadelDeciderInterface {
            public function __construct(private bool|\Throwable $answer) {}

            #[\Override]
            public function decide(array $questions): array
            {
                if ($this->answer instanceof \Throwable) {
                    throw $this->answer;
                }

                return array_fill(0, count($questions), new ZitadelAnswer($this->answer));
            }
        };
    }

    public function testGuardOptionsThatTheGuardDoesNotUseAreRefused(): void
    {
        $auth = $this->auth();
        $without = new ZitadelGuards(null, new ZitadelV4Dialect(), new ZitadelFixedClock(new \DateTimeImmutable('@0')));
        $expectation = new ZitadelExpectation($this->issuer->issuer, [new ZitadelAudience('https://api.test')]);
        $address = new ZitadelResourceUrl('https://api.example.com');
        $refused = [
            'signIn' => static fn() => $auth->guards->login(signIn: new ZitadelSignInOptions(flowPurpose: 'reauth')),
            'team' => static fn() => new ZitadelPermissionGuard(new ZitadelScopeDecider(), new ZitadelScope('orders'), new ZitadelTeamId('acme')),
            'proofs' => static fn() => $auth->guards->reject(expectation: $expectation, address: $address),
            'expectation' => static fn() => $without->reject(expectation: $expectation),
            'callers' => static fn() => $without->reject([ZitadelPrincipalKind::Service]),
        ];
        foreach ($refused as $field => $build) {
            try {
                $build();
                self::fail('not refused: ' . $field);
            } catch (ZitadelConfigInvalidException $e) {
                self::assertSame($field, $e->field);
            }
        }
    }

    public function testAHostedGuardSendsToTheLoginPage(): void
    {
        $auth = $this->hostedAuth();
        $result = $auth->guards->login()->decide($this->browse('GET', '/reports?tab=open', [self::OWN => 'ended'], ['Accept' => 'text/html']));

        self::assertInstanceOf(ZitadelRedirect::class, $result);
        self::assertSame('/login?next=%2Freports%3Ftab%3Dopen', $result->location->toRawString());
        self::assertSame(0, $result->cookies[0]->maxAge ?? null);
    }

    public function testAGuardCanHaveItsOwnSignInOptions(): void
    {
        $auth = $this->hostedAuth();
        $result = $auth->guards->login(signIn: new ZitadelSignInOptions(flowPurpose: 'reauth', teamId: 'acme'))->decide($this->browse('GET', '/a', [], ['Accept' => 'text/html']));

        self::assertInstanceOf(ZitadelRedirect::class, $result);
        self::assertSame('/login?flow_purpose=reauth&next=%2Fa&team_id=acme', $result->location->toRawString());
    }

    public function testAHostedGuardRefusesAWrite(): void
    {
        $result = $this->hostedAuth()->guards->login()->decide($this->browse('POST', '/a'));

        self::assertInstanceOf(ZitadelRefuse::class, $result);
        self::assertSame(401, $result->status);
    }

    public function testAHostedGuardAnswers401ToAGetThatIsNoPageLoad(): void
    {
        $result = $this->hostedAuth()->guards->login()->decide($this->browse('GET', '/a'));

        self::assertInstanceOf(ZitadelRefuse::class, $result);
        self::assertSame(401, $result->status);
        self::assertSame('Bearer', $result->challenge?->toHeader());
    }

    public function testAHostedGuardAnswers503WithoutAVerdict(): void
    {
        $this->override = static fn(): ResponseInterface => self::json(429, []);
        $result = $this->hostedAuth()->guards->login()->decide($this->browse('GET', '/a', [self::OWN => 'live']));

        self::assertInstanceOf(ZitadelRefuse::class, $result);
        self::assertSame(503, $result->status);
        self::assertSame([], $result->cookies);
    }

    public function testAHostedUserPassesTheLoginGuard(): void
    {
        $result = $this->hostedAuth()->guards->login()->decide($this->browse('GET', '/a', [self::OWN => 'live']));

        self::assertInstanceOf(ZitadelProceed::class, $result);
        self::assertSame('ada', $result->principal?->id->value);
    }

    public function testALoginPageBehindItsGuardIsAnError(): void
    {
        $result = $this->hostedAuth()->guards->login()->decide($this->browse('GET', '/login/', [], ['Accept' => 'text/html']));

        self::assertInstanceOf(ZitadelRefuse::class, $result);
        self::assertSame(500, $result->status);
        self::assertSame(ZitadelErrorCode::ConfigInvalid, $result->errorCode);
    }

    public function testSignedOutGuard(): void
    {
        $guard = $this->hostedAuth()->guards->signedOut('/home');
        $signedIn = $guard->decide($this->browse('GET', '/login', [self::OWN => 'live']));

        self::assertInstanceOf(ZitadelRedirect::class, $signedIn);
        self::assertSame('/home', $signedIn->location->toRawString());
        self::assertInstanceOf(ZitadelProceed::class, $guard->decide($this->browse('GET', '/login?flow_purpose=reauth', [self::OWN => 'live'])));
        self::assertInstanceOf(ZitadelRefuse::class, $guard->decide($this->browse('GET', '/home/', [self::OWN => 'live'])));
    }

    public function testAVisitorOfTheSignedOutPageHasNoCaller(): void
    {
        $guard = $this->hostedAuth()->guards->signedOut();
        $visitor = $guard->decide($this->browse('GET', '/login'));
        $this->override = static fn(): ResponseInterface => self::json(500, []);
        $unknown = $guard->decide($this->browse('GET', '/login', [self::OWN => 'live']));

        foreach ([$visitor, $unknown] as $result) {
            self::assertInstanceOf(ZitadelProceed::class, $result);
            self::assertNull($result->principal);
            self::assertNull($result->session);
        }
    }

    public function testASignedOutGuardNeedsALocalTarget(): void
    {
        $this->expectException(ZitadelConfigInvalidException::class);

        self::fail('Accepted: ' . $this->hostedAuth()->guards->signedOut('//evil.example')::class);
    }

    public function testARejectGuardChecksProofsAnswers429ToAUserWithTooManyUnexpiredProofs(): void
    {
        $api = 'https://orders.example.com';
        $sender = new ZitadelDPoPSender(DpopKeys::es256(), $this->clock);
        $claims = ['sub' => 'ada', 'auth_time' => 1_700_000_000, 'cnf' => ['jkt' => $sender->thumbprint]];
        $verifier = self::createStub(ZitadelTokenVerifierInterface::class);
        $verifier->method('verify')->willReturnCallback(
            static fn() => new ZitadelV4Dialect()->principal(new ZitadelClaims($claims)),
        );
        $guard = new ZitadelRejectGuard(
            $verifier,
            expectation: new ZitadelExpectation($this->issuer->issuer, [new ZitadelAudience($api)]),
            address: new ZitadelResourceUrl($api),
            proofs: [new ZitadelDPoPChecker(new ZitadelReplayGuard($this->cache), $this->clock, maxProofsPerUser: 1)],
        );
        $signed = static function () use ($sender, $api): ServerRequest {
            $proof = $sender->prove(new ServerRequest('GET', $api . '/orders'), new ZitadelAccessToken('at'));
            self::assertInstanceOf(ServerRequest::class, $proof);

            return $proof->withUri(new \Nyholm\Psr7\Uri('/orders'));
        };
        $guard->decide($signed());

        $result = $guard->decide($signed());

        self::assertInstanceOf(ZitadelRefuse::class, $result);
        self::assertSame(429, $result->status);
        self::assertSame(['Retry-After' => '5'], $result->headers);
        self::assertNull($result->challenge);
    }

    public function testARejectGuardChecksProofs(): void
    {
        $api = 'https://orders.example.com';
        $sender = new ZitadelDPoPSender(DpopKeys::es256(), $this->clock);
        $claims = ['sub' => 'ada', 'auth_time' => 1_700_000_000, 'cnf' => ['jkt' => $sender->thumbprint]];
        $verifier = self::createStub(ZitadelTokenVerifierInterface::class);
        $verifier->method('verify')->willReturnCallback(
            static fn() => new ZitadelV4Dialect()->principal(new ZitadelClaims($claims)),
        );
        $expectation = new ZitadelExpectation($this->issuer->issuer, [new ZitadelAudience($api)]);
        $checker = new ZitadelDPoPChecker(new ZitadelReplayGuard($this->cache), $this->clock);
        $plain = new ZitadelRejectGuard($verifier, expectation: $expectation);
        $proven = new ZitadelRejectGuard($verifier, expectation: $expectation, address: new ZitadelResourceUrl($api), proofs: [$checker]);
        $signed = static function () use ($sender, $api): ServerRequest {
            $proof = $sender->prove(new ServerRequest('GET', $api . '/orders'), new ZitadelAccessToken('at'));
            self::assertInstanceOf(ServerRequest::class, $proof);

            return $proof->withUri(new \Nyholm\Psr7\Uri('/orders'));
        };
        $bearer = new ServerRequest('GET', '/orders', ['Authorization' => 'Bearer at']);
        $cases = [
            'a bound token as bearer' => [$proven, $bearer, 'DPoP error="invalid_token"'],
            'a bound bearer token, no proofs' => [$plain, $bearer, 'Bearer error="invalid_token"'],
            'DPoP without a checker' => [$plain, $signed(), 'Bearer error="invalid_token"'],
            'no token' => [$proven, new ServerRequest('GET', '/orders'), 'DPoP algs='],
        ];
        self::assertInstanceOf(ZitadelProceed::class, $proven->decide($signed()));
        foreach ($cases as $name => [$guard, $request, $says]) {
            $result = $guard->decide($request);

            self::assertInstanceOf(ZitadelRefuse::class, $result, $name);
            self::assertSame(401, $result->status, $name);
            self::assertStringContainsString($says, (string) $result->challenge?->toHeader(), $name);
        }
        $broken = [
            'no expectation' => static fn() => new ZitadelRejectGuard($verifier, address: new ZitadelResourceUrl($api), proofs: [$checker]),
            'plain http' => static fn() => new ZitadelRejectGuard($verifier, expectation: $expectation, address: new ZitadelResourceUrl('http://orders.example.com'), proofs: [$checker]),
            'no checker' => static fn() => new ZitadelRejectGuard($verifier, expectation: $expectation, address: new ZitadelResourceUrl($api)),
            'no address' => static fn() => new ZitadelRejectGuard($verifier, expectation: $expectation, proofs: [$checker]),
        ];
        foreach ($broken as $name => $build) {
            try {
                $build();
                self::fail($name);
            } catch (ZitadelConfigInvalidException) {
                $this->addToAssertionCount(1);
            }
        }
    }

    public function testAllKeepsTheHeadersOfEveryGuard(): void
    {
        $adding = function (string $name, string $value): ZitadelGuardInterface {
            $guard = self::createStub(ZitadelGuardInterface::class);
            $guard->method('decide')->willReturn(new ZitadelProceed(headers: [$name => $value]));

            return $guard;
        };
        $all = new ZitadelAllGuards($adding('DPoP-Nonce', 'n'), $adding('X-Other', 'o'), $adding('X-Other', 'p'));

        $result = $all->decide($this->request());

        self::assertInstanceOf(ZitadelProceed::class, $result);
        self::assertSame(['DPoP-Nonce' => 'n', 'X-Other' => ['o', 'p']], $result->headers);
    }

    private const string API = 'https://orders.example.com';

    /** @return array{ZitadelAuth, ZitadelGuardInterface, ServerRequestInterface} */
    private function mixed(bool $mfa = false, ?string $actor = null, bool $admin = false): array
    {
        $auth = $this->auth();
        $now = $this->clock->now()->getTimestamp();
        $token = $this->issuer->sign([
            'aud' => self::API,
            'sub' => 'bob',
            'auth_time' => $now,
            'amr' => $mfa ? ['mfa'] : ['pwd'],
            ...($actor === null ? [] : ['act' => ['sub' => $actor]]),
            ...($admin ? ['team_id' => 'acme', 'roles' => ['admin']] : []),
        ], $now);
        $ada = $this->ada()->inTeam(new ZitadelTeamId('acme'))->withRole(new ZitadelRole('admin'));
        $request = $ada->request($this->factory, 'GET', '/orders')->withHeader('Authorization', 'Bearer ' . $token);

        return [$auth, $auth->resource(new ZitadelResourceUrl(self::API))->guard(), $request];
    }

    private static function answers(ZitadelGuardInterface $guard, ServerRequestInterface $request): int
    {
        $result = $guard->decide($request);

        return $result instanceof ZitadelRefuse ? $result->status : 299;
    }

    public function testRefusesATokenWithoutTheRoleNextToTheSessionOfAnAdmin(): void
    {
        [$auth, $resource, $request] = $this->mixed();
        $admin = $auth->guards->role(new ZitadelRole('admin'), new ZitadelTeamId('acme'));

        self::assertSame(403, self::answers($auth->guards->all($resource, $admin), $request));
    }

    public function testRefusesStepUpOnTheTokenCallerNextToAStrongerSession(): void
    {
        [$auth, $resource, $request] = $this->mixed();
        $stepUp = $auth->guards->stepUp(new ZitadelAssurance(mfa: true));
        $strong = $this->ada()->withMfa()->request($this->factory, 'GET', '/orders');
        $request = $strong->withHeader('Authorization', $request->getHeaderLine('Authorization'));

        self::assertSame(401, self::answers($auth->guards->all($resource, $stepUp), $request));
    }

    public function testRefusesAnActorTokenNextToTheSessionOfACallerWithoutAnActor(): void
    {
        [$auth, $resource, $request] = $this->mixed(actor: 'eve');

        self::assertSame(403, self::answers($auth->guards->all($resource, $auth->guards->noActor()), $request));
    }

    public function testChecksTheTokenCallerNextToAWeakerSession(): void
    {
        [$auth, $resource, $request] = $this->mixed(mfa: true);
        $result = $auth->guards->all($resource, $auth->guards->stepUp(new ZitadelAssurance(mfa: true)))->decide($request);

        self::assertInstanceOf(ZitadelProceed::class, $result);
        self::assertSame('bob', $result->principal?->id->value);
    }

    public function testRefusesAResourceGuardThatFindsAnotherCallerThanTheSession(): void
    {
        [$auth, $resource, $request] = $this->mixed();
        $result = $auth->guards->all($auth->guards->login(), $resource)->decide($request);

        self::assertInstanceOf(ZitadelRefuse::class, $result);
        self::assertSame(401, $result->status);
    }

    public function testDoesNotPassTheRoleOfAnotherInstanceOnTheTokenCaller(): void
    {
        [, $resource, $request] = $this->mixed(admin: true);
        $other = $this->auth();
        $admin = $other->guards->role(new ZitadelRole('admin'), new ZitadelTeamId('acme'));

        // The other instance looks for its own caller, so the token of this one never passes it.
        self::assertNotInstanceOf(ZitadelProceed::class, $other->guards->all($resource, $admin)->decide($request));
    }

    public function testRefusesStackedGuardsThatFindDifferentCallers(): void
    {
        [$auth, $resource, $request] = $this->mixed();
        $inner = $auth->guards->middleware($auth->guards->role(new ZitadelRole('admin'), new ZitadelTeamId('acme')));
        $handler = new readonly class ($inner, $request) implements RequestHandlerInterface {
            public function __construct(private ZitadelGuardMiddleware $inner, private ServerRequestInterface $original) {}

            #[\Override]
            public function handle(ServerRequestInterface $request): ResponseInterface
            {
                return $this->inner->process(
                    $request->withAttribute(ZitadelUserSession::class, $this->original->getAttribute(ZitadelUserSession::class)),
                    new class implements RequestHandlerInterface {
                        #[\Override]
                        public function handle(ServerRequestInterface $request): ResponseInterface
                        {
                            return new \Nyholm\Psr7\Response();
                        }
                    },
                );
            }
        };

        self::assertSame(401, $auth->guards->middleware($resource)->process($request, $handler)->getStatusCode());
    }

    public function testKeepsTheCheckedCallerBehindTheSessionMiddleware(): void
    {
        [$auth, $resource, $request] = $this->mixed();
        $seen = new class implements RequestHandlerInterface {
            public ?ServerRequestInterface $request = null;

            #[\Override]
            public function handle(ServerRequestInterface $request): ResponseInterface
            {
                $this->request = $request;

                return new \Nyholm\Psr7\Response();
            }
        };
        $handler = new readonly class ($auth->sessionMiddleware(), $seen) implements RequestHandlerInterface {
            public function __construct(private MiddlewareInterface $session, private RequestHandlerInterface $seen) {}

            #[\Override]
            public function handle(ServerRequestInterface $request): ResponseInterface
            {
                return $this->session->process($request, $this->seen);
            }
        };

        $auth->guards->middleware($resource)->process($request, $handler);

        $principal = $seen->request?->getAttribute(ZitadelPrincipal::class);
        self::assertInstanceOf(ZitadelPrincipal::class, $principal);
        self::assertSame('bob', $principal->id->value);
        self::assertNull($seen->request?->getAttribute(ZitadelUserSession::class));
    }

    public function testAnAssuranceWithAMaxAgeOfZeroIsRefused(): void
    {
        $this->expectException(ZitadelConfigInvalidException::class);
        new ZitadelAssurance(maxAge: new \DateInterval('PT0S'));
    }

    public function testAllStopsAtTheFirstGuardThatDoesNotProceed(): void
    {
        $refusing = new class implements ZitadelGuardInterface {
            #[\Override]
            public function decide(ServerRequestInterface $request): ZitadelRefuse
            {
                return new ZitadelRefuse(403, ZitadelErrorCode::PermissionMissing);
            }
        };
        $unreached = new class implements ZitadelGuardInterface {
            #[\Override]
            public function decide(ServerRequestInterface $request): ZitadelProceed
            {
                throw new \LogicException('A guard after a refusal ran.');
            }
        };

        $result = $this->auth()->guards->all($refusing, $unreached)->decide($this->request());

        self::assertInstanceOf(ZitadelRefuse::class, $result);
        self::assertSame(403, $result->status);
    }

    public function testAStepUpAfterAnApiGuardChallengesTheBearerCaller(): void
    {
        [$auth, $resource, $request] = $this->mixed();

        $result = $auth->guards->all($resource, $auth->guards->stepUp(new ZitadelAssurance(mfa: true)))->decide($request);

        self::assertInstanceOf(ZitadelRefuse::class, $result);
        self::assertSame('Bearer error="insufficient_user_authentication", acr_values="mfa"', $result->challenge?->toHeader());
    }

    public function testAllRefusesAServiceCallerThatALaterApiGuardDoesNotAccept(): void
    {
        $auth = $this->auth();
        $expectation = new ZitadelExpectation($this->issuer->issuer, [new ZitadelAudience('https://api.test')], 'at+jwt');
        $token = $this->issuer->sign(['aud' => 'https://api.test', 'sub' => 'svc', 'client_id' => 'svc'], $this->clock->now()->getTimestamp());
        $request = $this->request()->withHeader('Authorization', 'Bearer ' . $token);
        $both = $auth->guards->reject([ZitadelPrincipalKind::User, ZitadelPrincipalKind::Service], $expectation);
        $users = $auth->guards->reject([ZitadelPrincipalKind::User], $expectation);

        $result = $auth->guards->all($both, $users)->decide($request);

        self::assertInstanceOf(ZitadelRefuse::class, $result);
        self::assertSame(403, $result->status);
        self::assertNull($result->challenge);
    }

    public function testLoginDoesNotPassAServiceTokenAfterAGuardFoundIt(): void
    {
        $auth = $this->auth();
        $expectation = new ZitadelExpectation($this->issuer->issuer, [new ZitadelAudience('https://api.test')], 'at+jwt');
        $token = $this->issuer->sign(['aud' => 'https://api.test', 'sub' => 'svc', 'client_id' => 'svc'], $this->clock->now()->getTimestamp());
        $request = $this->request()->withHeader('Authorization', 'Bearer ' . $token);
        $both = $auth->guards->reject([ZitadelPrincipalKind::User, ZitadelPrincipalKind::Service], $expectation);

        $result = $auth->guards->all($both, $auth->guards->login())->decide($request);

        self::assertInstanceOf(ZitadelRefuse::class, $result);
        self::assertSame(401, $result->status);
    }

    public function testAllRefusesAGuardThatFindsAnotherCaller(): void
    {
        $result = $this->auth()->guards->all(self::findsCaller('ada'), self::findsCaller('eve'))->decide($this->request());

        self::assertInstanceOf(ZitadelRefuse::class, $result);
        self::assertSame(403, $result->status);
    }

    public function testARejectGuardAnswers401ToASessionThatCannotBeRenewed(): void
    {
        $auth = $this->auth();
        $cookies = $this->logIn($auth)->cookies;
        $this->clock->advance(new \DateInterval('PT10M'));
        $this->issuer->answer('/token', ['error' => 'invalid_grant'], 400);

        $result = $auth->guards->reject()->decide($this->request($cookies));

        self::assertInstanceOf(ZitadelRefuse::class, $result);
        self::assertSame(401, $result->status);
    }

    public function testAnotherInstancesLoginIsNotPassedTheCallerOfThisOne(): void
    {
        $owner = $this->auth();
        $request = $this->asAdminOwnedBy($owner);

        $result = $owner->guards->all($owner->guards->login(), $this->auth()->guards->login())->decide($request);

        self::assertInstanceOf(ZitadelRedirect::class, $result);
    }

    public function testAnotherInstancesRoleIsNotPassedTheSessionOfThisOne(): void
    {
        $owner = $this->auth();
        $request = $this->asAdminOwnedBy($owner);
        $role = $this->auth()->guards->role(new ZitadelRole('admin'), new ZitadelTeamId('acme'));

        $result = $owner->guards->all($owner->guards->login(), $role)->decide($request);

        self::assertInstanceOf(ZitadelRedirect::class, $result);
    }

    public function testAnotherInstancesRejectDoesNotReuseTheCallerOfThisOne(): void
    {
        $owner = $this->auth();
        $request = $this->asAdminOwnedBy($owner);

        $result = $owner->guards->all($owner->guards->reject(), $this->auth()->guards->reject())->decide($request);

        self::assertInstanceOf(ZitadelRefuse::class, $result);
        self::assertSame(401, $result->status);
    }

    public function testAGuardSignInOptionsReplaceThoseOfTheSettings(): void
    {
        $auth = $this->hostedAuth($this->hostedConfig(signIn: new ZitadelSignInOptions(teamId: 'acme')));

        $result = $auth->guards->login(signIn: new ZitadelSignInOptions(flowPurpose: 'reauth'))->decide($this->browse('GET', '/a', [], ['Accept' => 'text/html']));

        self::assertInstanceOf(ZitadelRedirect::class, $result);
        self::assertSame('/login?flow_purpose=reauth&next=%2Fa', $result->location->toRawString());
    }

    #[DataProvider('signedInLoginPages')]
    public function testASignedInUserOnALoginPageWithWorkLeftProceeds(string $target): void
    {
        $guard = $this->hostedAuth()->guards->signedOut('/home');

        self::assertInstanceOf(ZitadelProceed::class, $guard->decide($this->browse('GET', $target, [self::OWN => 'live'])));
    }

    /** @return iterable<string, array{string}> */
    public static function signedInLoginPages(): iterable
    {
        yield 'a flow' => ['/login?flow=1'];
        yield 'an auth request' => ['/login?auth_request=1'];
    }

    public function testASignedInUserOnAnotherLoginPageIsSentHome(): void
    {
        $guard = $this->hostedAuth()->guards->signedOut('/home');

        $result = $guard->decide($this->browse('GET', '/login?flow_purpose=login', [self::OWN => 'live']));

        self::assertInstanceOf(ZitadelRedirect::class, $result);
        self::assertSame('/home', $result->location->toRawString());
    }

    public function testARoleGuardKeepsTheTeamItIsGiven(): void
    {
        self::assertInstanceOf(ZitadelGuardInterface::class, $this->auth()->guards->role(new ZitadelRole('admin'), new ZitadelTeamId('acme')));
    }

    private function asAdminOwnedBy(ZitadelAuth $auth): ServerRequestInterface
    {
        $request = $this->asAdmin()->withHeader('Accept', 'text/html');
        $session = $request->getAttribute(ZitadelUserSession::class);
        self::assertInstanceOf(ZitadelUserSession::class, $session);
        SessionOwner::keep($session, $auth->sessions);

        return $request;
    }

    private static function findsCaller(string $id): ZitadelGuardInterface
    {
        return new readonly class ($id) implements ZitadelGuardInterface {
            public function __construct(private string $id) {}

            #[\Override]
            public function decide(ServerRequestInterface $request): ZitadelProceed
            {
                return new ZitadelProceed(new ZitadelPrincipal(ZitadelPrincipalKind::User, new ZitadelUserId($this->id), new ZitadelClaims([])));
            }
        };
    }
}
