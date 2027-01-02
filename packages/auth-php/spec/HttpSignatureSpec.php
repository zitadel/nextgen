<?php

declare(strict_types=1);

use Nyholm\Psr7\Request;
use Psr\Http\Message\ResponseInterface;
use Psr\Http\Message\ServerRequestInterface;
use Psr\Http\Server\RequestHandlerInterface;
use Zitadel\Auth\Dialect\ZitadelPrincipalKind;
use Zitadel\Auth\Identifier\ZitadelKeyId;
use Zitadel\Auth\Identifier\ZitadelResourceUrl;
use Zitadel\Auth\Jose\ZitadelPemSigner;
use Zitadel\Auth\Proof\ZitadelHttpSignatureChecker;
use Zitadel\Auth\Proof\ZitadelHttpSignatureSender;
use Zitadel\Auth\Proof\ZitadelReplayGuard;
use Zitadel\Auth\Resource\ZitadelProtectedResource;
use Zitadel\Auth\Spec\MockServer;
use Zitadel\Auth\Spec\SpecFixture;
use Zitadel\Auth\Token\ZitadelAuthorizedClient;

function zitadelSigner(): ZitadelPemSigner
{
    return ZitadelPemSigner::fromPem(MockServer::clientKey(), 'RS256', new ZitadelKeyId('agent'));
}

/** An application whose API accepts only signed requests. */
function zitadelSignedApi(): SpecFixture
{
    $app = SpecFixture::start('jobs');
    $api = $app->auth->resource(
        new ZitadelResourceUrl(SpecFixture::API),
        callers: [ZitadelPrincipalKind::Service],
        proofs: [new ZitadelHttpSignatureChecker([zitadelSigner()->publicKey()], $app->clock, replayGuard: new ZitadelReplayGuard($app->cache))],
    );
    $app->protect('/api', $api);
    $app->router->hosts['orders.example.com'] = new readonly class ($app, $api) implements RequestHandlerInterface {
        public function __construct(private SpecFixture $app, private ZitadelProtectedResource $api) {}

        public function handle(ServerRequestInterface $request): ResponseInterface
        {
            return $this->app->auth->guards->middleware($this->api)->process($request, new class implements RequestHandlerInterface {
                public function handle(ServerRequestInterface $request): ResponseInterface
                {
                    return new \Nyholm\Psr7\Response(200);
                }
            });
        }
    };

    return $app;
}

/** A client that signs what it sends to the API. */
function zitadelAgent(SpecFixture $app): ZitadelAuthorizedClient
{
    return new ZitadelAuthorizedClient(
        $app->transport,
        $app->auth->serviceTokens(resource: new ZitadelResourceUrl(SpecFixture::API)),
        [SpecFixture::API],
        new ZitadelHttpSignatureSender(zitadelSigner(), 'agent', $app->clock),
    );
}

/** The last request that reached the API. */
function zitadelSentToApi(SpecFixture $app): \Psr\Http\Message\RequestInterface
{
    $sent = array_filter($app->transport->requests, static fn($r): bool => $r->getUri()->getHost() === 'orders.example.com');

    return $sent[array_key_last($sent) ?? throw new \RuntimeException('Nothing was sent to the API.')];
}

it('accepts a signed request', function (): void {
    $app = zitadelSignedApi();

    $response = zitadelAgent($app)->sendRequest(new Request('POST', SpecFixture::API . '/api', [], '{"a":1}'));

    expect($response->getStatusCode())->toBe(200);
});

it('refuses a request whose body was changed', function (): void {
    $app = zitadelSignedApi();
    zitadelAgent($app)->sendRequest(new Request('POST', SpecFixture::API . '/api', [], '{"a":1}'));
    $sent = zitadelSentToApi($app);

    $response = $app->router->sendRequest($sent->withBody(new \Nyholm\Psr7\Factory\Psr17Factory()->createStream('{"a":2}')));

    expect($response->getStatusCode())->toBe(401);
});

it('refuses a request that was sent before', function (): void {
    $app = zitadelSignedApi();
    zitadelAgent($app)->sendRequest(new Request('GET', SpecFixture::API . '/api'));
    $sent = zitadelSentToApi($app);

    $response = $app->router->sendRequest($sent);

    expect($response->getStatusCode())->toBe(401);
});

it('needs the signature when the API checks it', function (): void {
    $app = zitadelSignedApi();
    $token = $app->token(['resource' => SpecFixture::API]);

    $response = $app->send('GET', '/api', ['Authorization' => 'Bearer ' . $token]);
    $signed = zitadelAgent($app)->sendRequest(new Request('GET', SpecFixture::API . '/api'));

    expect($response->getStatusCode())->toBe(401)->and($signed->getStatusCode())->toBe(200);
});
