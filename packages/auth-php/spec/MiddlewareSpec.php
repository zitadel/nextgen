<?php

declare(strict_types=1);

use Nyholm\Psr7\Response;
use Psr\Http\Message\ResponseInterface;
use Psr\Http\Message\ServerRequestInterface;
use Psr\Http\Server\RequestHandlerInterface;
use Zitadel\Auth\Dialect\ZitadelPrincipal;
use Zitadel\Auth\Guard\ZitadelGuardInterface;
use Zitadel\Auth\Guard\ZitadelProceed;
use Zitadel\Auth\Spec\SpecFixture;

/** Runs the session middleware and answers with the caller. */
function zitadelMiddleware(SpecFixture $app, ?ZitadelPrincipal $planted = null): ResponseInterface
{
    $request = $app->request('GET', '/me');
    if ($planted !== null) {
        $request = $request->withAttribute(ZitadelPrincipal::class, $planted);
    }

    return $app->auth->sessionMiddleware()->process($request, new class implements RequestHandlerInterface {
        public function handle(ServerRequestInterface $request): ResponseInterface
        {
            $principal = $request->getAttribute(ZitadelPrincipal::class);

            return new Response(200, [], $principal instanceof ZitadelPrincipal ? $principal->id->value : 'guest');
        }
    });
}

it('gives the handler the caller of the session', function (): void {
    $app = SpecFixture::start();
    $app->visit('/orders');

    $response = zitadelMiddleware($app);

    expect((string) $response->getBody())->toBe('ada');
});

it('lets a request without a session through as a guest', function (): void {
    $app = SpecFixture::start();

    $response = zitadelMiddleware($app);

    expect((string) $response->getBody())->toBe('guest');
});

it('drops a caller that an earlier part planted', function (): void {
    $app = SpecFixture::start();
    $app->visit('/orders');
    $planted = $app->session()->principal($app->auth->options->dialect);
    $app->cookies = [];

    $response = zitadelMiddleware($app, $planted);

    expect((string) $response->getBody())->toBe('guest');
});

/** Runs a guard in front of a handler that answers with the body of the request. */
function zitadelBodyThrough(SpecFixture $app, ZitadelGuardInterface $guard, string $body): ResponseInterface
{
    $request = $app->request('POST', '/api', body: $body);

    return $app->auth->guards->middleware($guard)->process($request, new class implements RequestHandlerInterface {
        public function handle(ServerRequestInterface $request): ResponseInterface
        {
            return new Response(200, [], (string) $request->getBody());
        }
    });
}

it('leaves the body of a request to the handler after a guard reads it', function (): void {
    $app = SpecFixture::start();
    $guard = new class implements ZitadelGuardInterface {
        public function decide(ServerRequestInterface $request): ZitadelProceed
        {
            (string) $request->getBody();

            return new ZitadelProceed();
        }
    };

    $response = zitadelBodyThrough($app, $guard, 'hello');

    expect((string) $response->getBody())->toBe('hello');
});

it('writes the renewed cookie', function (): void {
    $app = SpecFixture::start('short');
    $app->visit('/orders');

    $response = zitadelMiddleware($app);

    expect($response->getHeaderLine('Set-Cookie'))->toStartWith('__Host-zitadel-session=');
});
