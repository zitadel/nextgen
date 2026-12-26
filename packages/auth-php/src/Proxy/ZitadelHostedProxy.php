<?php

declare(strict_types=1);

namespace Zitadel\Auth\Proxy;

use Psr\Http\Message\ResponseInterface;
use Psr\Http\Message\ServerRequestInterface;
use Psr\Http\Server\RequestHandlerInterface;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Identifier\ZitadelIssuer;
use Zitadel\Auth\Port\ZitadelHttp;
use Zitadel\Auth\Session\ZitadelHostedSession;

/**
 * Serves the web components on the origin of the application, under `/__nextgen`, and passes the
 * calls to ZITADEL.
 */
final readonly class ZitadelHostedProxy implements RequestHandlerInterface
{
    public const string PATH = '/__nextgen';

    private const int MAX_BYTES = 1_048_576;

    private ZitadelProxyHeaders $headers;

    public function __construct(
        private ZitadelHostedSession $hosted,
        private ZitadelIssuer $server,
        private \Uri\Rfc3986\Uri $app,
        private ZitadelHttp $http,
    ) {
        if ($app->getRawHost() === null) {
            throw new ZitadelConfigInvalidException('redirectUrl', 'has no host');
        }
        $this->headers = new ZitadelProxyHeaders($hosted->cookieName, $app, self::PATH);
    }

    #[\Override]
    public function handle(ServerRequestInterface $request): ResponseInterface
    {
        $path = $request->getUri()->getPath();
        $rest = str_starts_with($path, self::PATH) ? substr($path, strlen(self::PATH)) : '';
        if (!$this->allowed($rest)) {
            return $this->http->responseFactory->createResponse(404);
        }
        $body = $request->getBody();
        if ($body->isSeekable()) {
            $body->rewind();
        }
        $content = '';
        while (!$body->eof() && strlen($content) <= self::MAX_BYTES) {
            $content .= $body->read(8192);
        }
        if (strlen($content) > self::MAX_BYTES) {
            return $this->http->responseFactory->createResponse(413);
        }
        $query = $request->getUri()->getQuery();
        $address = rtrim($this->server->value, '/') . $rest . ($query === '' ? '' : '?' . $query);
        $forward = $this->headers->request(
            $request,
            $this->http->requestFactory->createRequest($request->getMethod(), $address),
        )->withBody($this->http->streamFactory->createStream($content));
        // Only the exchange of a login that the application itself makes carries the secret.
        if ($this->needsSecret($request, $rest)) {
            $forward = $forward->withHeader('Authorization', 'Bearer ' . $this->hosted->projectSecret->reveal());
        }
        try {
            $response = $this->http->client->sendRequest($forward);
        } catch (\Psr\Http\Client\ClientExceptionInterface) {
            return $this->http->responseFactory->createResponse(502);
        }

        return $this->headers->response($response, $rest);
    }

    /** Limits the proxy to the API, the login providers and the OAuth paths of the own project. */
    private function allowed(string $rest): bool
    {
        // A dot segment or an encoded separator could leave the allowed paths.
        if (preg_match('#//|/\.{1,2}(/|$)|%2e|%2f|%5c|\\\\#i', $rest) === 1) {
            return false;
        }
        $own = '/oauth/' . rawurlencode($this->hosted->projectId->value);

        return array_any(
            ['/api/v1/', '/idp/', $own . '/', '/.well-known/oauth-authorization-server' . $own],
            static fn(string $prefix): bool => str_starts_with($rest, $prefix),
        );
    }

    private function needsSecret(ServerRequestInterface $request, string $rest): bool
    {
        $exchange = '/projects/' . rawurlencode($this->hosted->projectId->value) . '/sessions/exchange';
        $short = str_starts_with($rest, '/api/v1') ? substr($rest, 7) : $rest;
        if ($request->getMethod() !== 'POST' || $short !== $exchange) {
            return false;
        }
        $site = $request->getHeaderLine('Sec-Fetch-Site');
        if ($site !== '') {
            return $site === 'same-origin';
        }
        $origin = $request->getHeaderLine('Origin');
        if ($origin === '') {
            return true;
        }
        $uri = \Uri\Rfc3986\Uri::parse($origin);

        return $uri !== null && strcasecmp((string) $uri->getRawHost(), (string) $this->app->getRawHost()) === 0
            && $uri->getPort() === $this->app->getPort();
    }
}
