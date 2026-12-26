<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests;

use Zitadel\Auth\Config\ZitadelAuthConfig;
use Zitadel\Auth\Credential\ZitadelSecret;
use Zitadel\Auth\Dialect\ZitadelPrincipal;
use Zitadel\Auth\Dialect\ZitadelPrincipalKind;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Identifier\ZitadelClientId;
use Zitadel\Auth\Identifier\ZitadelProjectId;
use Zitadel\Auth\Identifier\ZitadelScope;
use Zitadel\Auth\Identifier\ZitadelUserId;
use Zitadel\Auth\Jose\ZitadelClaims;
use Zitadel\Auth\Permission\ZitadelAction;
use Zitadel\Auth\Session\ZitadelHostedSession;
use Zitadel\Auth\ZitadelAuth;
use Zitadel\Auth\ZitadelAuthOptions;

final class ZitadelAuthTest extends AuthTestCase
{
    public function testWorksWithoutWebLoginForAnApi(): void
    {
        $auth = new ZitadelAuth(
            new ZitadelAuthConfig($this->issuer->issuer, new ZitadelClientId('api')),
            $this->http(),
            $this->cache,
        );
        self::assertSame([], $this->issuer->requests);
        $this->expectException(ZitadelConfigInvalidException::class);

        $auth->login->start();
    }

    public function testAnswersPermissionQuestionsAndRefusesAnActionWithoutADecider(): void
    {
        $auth = $this->auth();
        $principal = new ZitadelPrincipal(ZitadelPrincipalKind::User, new ZitadelUserId('u'), new ZitadelClaims([]), scopes: [new ZitadelScope('a')]);

        self::assertTrue($auth->can($principal, new ZitadelScope('a'))->allowed);
        self::assertFalse($auth->can($principal, new ZitadelAction('x'))->allowed);
        self::assertSame([], $auth->canAll($principal, new ZitadelScope('a'), []));
        self::assertSame($this->issuer->issuer->value, $auth->metadata()->issuer->value);
        $auth->ready();
    }

    public function testMountsTheProxyInsteadOfTheLoginWithAHostedSession(): void
    {
        $source = new ZitadelHostedSession(new ZitadelProjectId('p'), new ZitadelSecret('s'), $this->http(), $this->clock);
        $routes = $this->auth(new ZitadelAuthOptions(sessionSource: $source, clock: $this->clock))->routes();

        self::assertSame(404, $routes->handle($this->request(path: '/auth/login'))->getStatusCode());
        $routes->handle($this->request(path: '/__nextgen/api/v1/x'));
        self::assertSame('/api/v1/x', array_last($this->issuer->requests)?->getUri()->getPath());
    }

    public function testRefusesASecretTogetherWithACredential(): void
    {
        $this->expectException(\Zitadel\Auth\Failure\ZitadelConfigInvalidException::class);

        $this->auth(new ZitadelAuthOptions(
            credential: new \Zitadel\Auth\Credential\ZitadelPublicCredential(new \Zitadel\Auth\Identifier\ZitadelClientId('app')),
        ));
    }

    public function testBuildsGuardsWithoutWebLogin(): void
    {
        $auth = new \Zitadel\Auth\ZitadelAuth($this->issuer->config(), $this->http(), $this->cache);

        self::assertNotNull($auth->guards->role(new \Zitadel\Auth\Identifier\ZitadelRole('a')));
        $this->expectException(\Zitadel\Auth\Failure\ZitadelConfigInvalidException::class);
        $auth->guards->login();
    }

    public function testServesTheLogoutReceiversOfTheOptions(): void
    {
        $receiver = new class implements \Zitadel\Auth\Logout\ZitadelLogoutReceiverInterface {
            public function receive(\Psr\Http\Message\ServerRequestInterface $request): \Psr\Http\Message\ResponseInterface
            {
                return new \Nyholm\Psr7\Response(202);
            }
        };
        $routes = $this->auth(new \Zitadel\Auth\ZitadelAuthOptions(clock: $this->clock, logoutReceivers: ['own' => $receiver]))->routes();

        self::assertSame(202, $routes->handle($this->request(method: 'POST', path: '/auth/own'))->getStatusCode());
    }

    public function testRefusesTwoLogoutReceiversOnOnePath(): void
    {
        $receiver = self::createStub(\Zitadel\Auth\Logout\ZitadelLogoutReceiverInterface::class);
        $auth = $this->auth(new \Zitadel\Auth\ZitadelAuthOptions(logoutReceivers: ['own' => $receiver, '/own/' => $receiver]));

        $this->expectException(\Zitadel\Auth\Failure\ZitadelConfigInvalidException::class);
        $auth->routes();
    }

    public function testTheDefaultGuardIsTheLoginGuardOrTheGivenOne(): void
    {
        self::assertInstanceOf(\Zitadel\Auth\Guard\ZitadelLoginGuard::class, $this->auth()->defaultGuard());
        $guard = new \Zitadel\Auth\Guard\ZitadelActorGuard();

        self::assertSame($guard, $this->auth(new \Zitadel\Auth\ZitadelAuthOptions(defaultGuard: $guard))->defaultGuard());
    }
}
