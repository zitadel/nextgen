<?php

declare(strict_types=1);

use Nyholm\Psr7\Response;
use Psr\Http\Message\ResponseInterface;
use Psr\Http\Message\ServerRequestInterface;
use Psr\Http\Server\RequestHandlerInterface;
use Zitadel\Auth\Credential\ZitadelRefreshToken;
use Zitadel\Auth\Failure\ZitadelServerRefusedException;
use Zitadel\Auth\Failure\ZitadelServerUnavailableException;
use Zitadel\Auth\Grant\ZitadelRefreshGrant;
use Zitadel\Auth\Logout\ZitadelLogoutStartOptions;
use Zitadel\Auth\Spec\SpecFixture;

/** The answer of the server to a refresh token, as the error it names. */
function zitadelRefreshError(SpecFixture $app, ZitadelRefreshToken $token): ?string
{
    try {
        SpecFixture::watch(fn() => $app->auth->tokenClient->send(new ZitadelRefreshGrant($token)))();
    } catch (\Zitadel\Auth\Failure\ZitadelServerRefusedException $exception) {
        return $exception->serverError;
    }

    return null;
}

function zitadelRefreshToken(SpecFixture $app): ZitadelRefreshToken
{
    $app->visit('/orders');

    return $app->session()->tokens->refreshToken ?? throw new \RuntimeException('There is no refresh token.');
}

it('cancels a refresh token at once', function (): void {
    $app = SpecFixture::start();
    $token = zitadelRefreshToken($app);

    $app->auth->tokens->revoke($token);

    expect(zitadelRefreshError($app, $token))->toBe('invalid_grant');
});

it('ends the session although the token could not be revoked', function (): void {
    $app = SpecFixture::start();
    zitadelRefreshToken($app);
    $app->transport->failNext(1);

    $app->send('POST', '/auth/logout');

    expect($app->get('/orders')->getStatusCode())->toBe(302);
});

it('tells the server to drop the token', function (): void {
    $app = SpecFixture::start();
    $token = $app->auth->serviceTokens()->token();

    $app->auth->tokens->revoke($token);

    expect($app->calls('/revoke'))->toBe(1);
});

it('revokes the refresh token of the session', function (): void {
    $app = SpecFixture::start();
    $token = zitadelRefreshToken($app);

    $app->auth->logout->start($app->request('POST', '/auth/logout'), new ZitadelLogoutStartOptions(revokeTokens: true));

    expect(zitadelRefreshError($app, $token))->toBe('invalid_grant');
});

it('revokes the tokens at the logout route', function (): void {
    $app = SpecFixture::start();
    $token = zitadelRefreshToken($app);

    $app->send('POST', '/auth/logout');

    expect(zitadelRefreshError($app, $token))->toBe('invalid_grant');
});

it('leaves the tokens alone at logout in code by default', function (): void {
    $app = SpecFixture::start();
    $token = zitadelRefreshToken($app);

    $app->auth->logout->start($app->request('POST', '/auth/logout'));

    expect(zitadelRefreshError($app, $token))->toBeNull();
});

it('reports a token that could not be cancelled', function (): void {
    $app = SpecFixture::start();
    $token = zitadelRefreshToken($app);
    $app->transport->failNext(1);

    expect(SpecFixture::watch(fn() => $app->auth->tokens->revoke($token)))->toThrow(ZitadelServerUnavailableException::class);
});

it('fails when the server refuses to revoke', function (): void {
    $app = SpecFixture::start();
    $token = zitadelRefreshToken($app);
    $path = (string) parse_url($app->auth->metadata()->endpoint('revocation_endpoint')->toString(), PHP_URL_PATH);
    $app->router->paths[$path] = new readonly class implements RequestHandlerInterface {
        #[\Override]
        public function handle(ServerRequestInterface $request): ResponseInterface
        {
            return new Response(400, [], '{"error":"unsupported_token_type"}');
        }
    };

    expect(SpecFixture::watch(fn() => $app->auth->tokens->revoke($token)))->toThrow(ZitadelServerRefusedException::class);
});
