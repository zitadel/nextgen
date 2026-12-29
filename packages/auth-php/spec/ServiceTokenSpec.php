<?php

declare(strict_types=1);

use Nyholm\Psr7\Response;
use Psr\Http\Message\ResponseInterface;
use Psr\Http\Message\ServerRequestInterface;
use Psr\Http\Server\RequestHandlerInterface;
use Zitadel\Auth\Failure\ZitadelServerRefusedException;
use Zitadel\Auth\Failure\ZitadelServerUnavailableException;
use Zitadel\Auth\Identifier\ZitadelResourceUrl;
use Zitadel\Auth\Identifier\ZitadelScope;
use Zitadel\Auth\Spec\SpecFixture;

it('gets a token without a user and can revoke it', function (): void {
    $app = SpecFixture::start();

    $token = $app->auth->serviceTokens([new ZitadelScope('jobs')], new ZitadelResourceUrl(SpecFixture::API))->token();

    $app->auth->tokens->revoke($token);

    expect($token->reveal())->toStartWith('eyJ')
        ->and($app->lastForm('/token'))->toMatchArray(['grant_type' => 'client_credentials', 'scope' => 'jobs', 'resource' => SpecFixture::API]);
});

it('passes on the refusal of a client that proves nothing', function (): void {
    $app = SpecFixture::start();
    $path = (string) parse_url($app->auth->metadata()->endpoint('token_endpoint')->toString(), PHP_URL_PATH);
    $app->router->paths[$path] = new readonly class implements RequestHandlerInterface {
        #[\Override]
        public function handle(ServerRequestInterface $request): ResponseInterface
        {
            return new Response(401, [], '{"error":"invalid_client"}');
        }
    };
    $error = null;

    try {
        SpecFixture::watch(fn() => $app->auth->serviceTokens()->token())();
    } catch (ZitadelServerRefusedException $exception) {
        $error = $exception->serverError;
    }

    expect($error)->toBe('invalid_client');
});

it('reuses the token while it lasts', function (): void {
    $app = SpecFixture::start();
    $source = $app->auth->serviceTokens();
    $source->token();

    $source->token();

    expect($app->calls('/token'))->toBe(1);
});

it('shares the sealed token with the next request', function (): void {
    $app = SpecFixture::start();
    $app->auth->serviceTokens()->token();

    $app->auth->serviceTokens()->token();

    expect($app->calls('/token'))->toBe(1);
});

it('gets a new token before the old one expires', function (): void {
    $app = SpecFixture::start();
    $source = $app->auth->serviceTokens();
    $source->token();
    $app->clock->advance(3590);

    $source->token();

    expect($app->calls('/token'))->toBe(2);
});

it('fails when the server cannot be reached', function (): void {
    $app = SpecFixture::start();
    $app->auth->metadata();
    $app->transport->failNext(1);

    expect(SpecFixture::watch(fn() => $app->auth->serviceTokens()->token()))->toThrow(ZitadelServerUnavailableException::class);
});
