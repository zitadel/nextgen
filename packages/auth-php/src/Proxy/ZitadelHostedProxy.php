<?php

declare(strict_types=1);

namespace Zitadel\Auth\Proxy;

use Psr\Http\Message\ResponseInterface;
use Psr\Http\Message\ServerRequestInterface;
use Psr\Http\Message\StreamInterface;
use Psr\Http\Server\RequestHandlerInterface;
use Zitadel\Auth\Config\ZitadelAuthConfig;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Failure\ZitadelProblem;
use Zitadel\Auth\Identifier\ZitadelIssuer;
use Zitadel\Auth\Login\ZitadelReturnTo;
use Zitadel\Auth\Port\ZitadelHttp;
use Zitadel\Auth\Session\ZitadelCookie;
use Zitadel\Auth\Session\ZitadelHostedSession;

/**
 * Serves the web components on the origin of the application, under `/__nextgen`, and passes the
 * calls to ZITADEL. It also answers `WELL_KNOWN_PATH`, where RFC 8414 puts the metadata of the
 * OAuth issuer that is served under `/__nextgen`.
 *
 * @internal
 */
final readonly class ZitadelHostedProxy implements RequestHandlerInterface
{
    public const string PATH = '/__nextgen';

    public const string WELL_KNOWN_PATH = '/.well-known/oauth-authorization-server' . self::PATH . '/oauth/';

    private const int MAX_BYTES = 1_048_576;

    /**
     * @param \Uri\Rfc3986\Uri|null $app the public address of the application; null reads it from each request
     * @param (\Closure(ServerRequestInterface): ?string)|null $clientAddress the address of the caller;
     *                                  `REMOTE_ADDR` when it gives none
     */
    public function __construct(
        private ZitadelHostedSession $hosted,
        private ZitadelIssuer $server,
        private ?\Uri\Rfc3986\Uri $app,
        private ZitadelHttp $http,
        private string $loginPath = ZitadelAuthConfig::DEFAULT_LOGIN_PATH,
        private ?\Closure $clientAddress = null,
    ) {
        if ($app !== null && $app->getRawHost() === null) {
            throw new ZitadelConfigInvalidException('redirectUrl', 'has no host');
        }
    }

    #[\Override]
    public function handle(ServerRequestInterface $request): ResponseInterface
    {
        $raw = $request->getUri()->getPath();
        // The path is matched as the server reads it.
        $path = rawurldecode($raw);
        if (preg_match('//u', $path) !== 1) {
            return $this->http->responseFactory->createResponse(404);
        }
        [$allowed, $foreign] = $this->allowed($raw, $path);
        if ($foreign) {
            // The answer of the server for an issuer that it does not serve.
            return $this->http->responseFactory->createResponse(404)
                ->withHeader('Content-Type', 'application/json')
                ->withHeader('Cache-Control', 'no-store')
                ->withBody($this->http->streamFactory->createStream('{"error":"invalid_request","error_description":"no authorization server at this issuer"}'));
        }
        if (!$allowed) {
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
        $upstream = str_starts_with($path, self::WELL_KNOWN_PATH)
            ? '/.well-known/oauth-authorization-server/oauth/' . substr($path, strlen(self::WELL_KNOWN_PATH))
            : substr($path, strlen(self::PATH));
        // Encoded again, so that nothing of the path is read as a query or a fragment.
        $upstream = strtr(rawurlencode($upstream), [
            '%2F' => '/', '%3A' => ':', '%40' => '@', '%21' => '!', '%24' => '$', '%26' => '&', '%27' => "'",
            '%28' => '(', '%29' => ')', '%2A' => '*', '%2B' => '+', '%2C' => ',', '%3B' => ';', '%3D' => '=',
        ]);
        $query = $request->getUri()->getQuery();
        $address = rtrim($this->server->value, '/') . $upstream . ($query === '' ? '' : '?' . $query);

        [$own, $shared] = $this->hosted->cookieNames($request);
        $probes = $request->getMethod() === 'GET' && $this->isSession($upstream, '/sessions/me')
            && ZitadelCookie::read($request, $own) === null;
        $app = $this->app ?? $this->origin($request);
        $given = $this->clientAddress === null ? null : ($this->clientAddress)($request);
        $peer = $given ?? $request->getServerParams()['REMOTE_ADDR'] ?? null;
        $headers = new ZitadelProxyHeaders(
            $own,
            $app,
            self::PATH,
            $this->loginPath,
            is_string($peer) ? $peer : '',
            $this->hosted->trustForwardedHeaders,
            $probes ? ZitadelCookie::read($request, $shared) : null,
        );
        $forward = $headers->request(
            $request,
            $this->http->requestFactory->createRequest($request->getMethod(), $address),
        )->withBody($this->http->streamFactory->createStream($content));
        // Only the exchange of a login that the application itself makes carries the secret.
        if (!$forward->hasHeader('Authorization') && $this->needsSecret($request, $upstream, $app)) {
            $forward = $forward->withHeader('Authorization', 'Bearer ' . $this->hosted->projectSecret->reveal());
        }
        try {
            $response = $this->http->client->sendRequest($forward);
        } catch (\Psr\Http\Client\ClientExceptionInterface) {
            return new ZitadelProblem(null, 'ZITADEL is not reachable', 502)->toResponse($this->http->responseFactory, $this->http->streamFactory);
        }

        return $this->answer($request, $response, $headers, $upstream, $probes);
    }

    /**
     * Rewrites the headers and keeps the cookie of the server and the one of the application in
     * step: a session that only the cookie of the server holds is copied when it is used, and
     * retired when the application signs in or out.
     */
    private function answer(
        ServerRequestInterface $request,
        ResponseInterface $response,
        ZitadelProxyHeaders $headers,
        string $upstream,
        bool $probes,
    ): ResponseInterface {
        $signedIn = array_any(
            $response->getHeader('Set-Cookie'),
            static fn(string $c): bool => preg_match('/^\s*(__Host-)?zitadel_session=/', $c) === 1,
        );
        $response = $headers->response($response, $request->getUri()->getPath());
        [, $shared] = $this->hosted->cookieNames($request);
        $token = ZitadelCookie::read($request, $shared);
        if ($token === null) {
            return $response;
        }
        $method = $request->getMethod();
        $signsOut = $method === 'DELETE' && $this->isSession($upstream, '/sessions/me');
        $signsIn = $method === 'POST' && $this->isSession($upstream, '/sessions/exchange')
            && $response->getStatusCode() < 300 && $signedIn;
        $cookie = null;
        if ($signsOut || $signsIn) {
            if ($this->hosted->retire($token, $signsOut)) {
                $cookie = $this->hosted->cookie($request, $shared, '', 0);
            }
        } elseif ($probes && $response->getStatusCode() === 200 && !$signedIn) {
            // Only the probe is kept in memory, so it has a limit.
            $body = self::probe($response->getBody());
            if ($body === null) {
                return new ZitadelProblem(null, 'ZITADEL is not reachable', 502)->toResponse($this->http->responseFactory, $this->http->streamFactory);
            }
            $response = $response->withBody($this->http->streamFactory->createStream($body));
            $cookie = $this->hosted->copy($request, $token, $response->getStatusCode(), $body);
        }

        return $cookie === null ? $response : ZitadelCookie::apply([$cookie], $response);
    }

    /** The whole answer of the session probe, or null when it is over the limit. */
    private static function probe(StreamInterface $stream): ?string
    {
        $body = '';
        while (!$stream->eof() && strlen($body) <= self::MAX_BYTES) {
            $body .= $stream->read(8192);
        }

        return strlen($body) > self::MAX_BYTES ? null : $body;
    }

    private function origin(ServerRequestInterface $request): \Uri\Rfc3986\Uri
    {
        [$scheme, $host] = $this->hosted->origin($request);

        return \Uri\Rfc3986\Uri::parse($scheme . '://' . $host)
            ?? throw new ZitadelConfigInvalidException('redirectUrl', 'cannot be read from the request');
    }

    /** True for a path of an operation on the sessions of the project, with or without the API prefix. */
    private function isSession(string $path, string $operation): bool
    {
        $short = str_starts_with($path, '/api/v1') ? substr($path, 7) : $path;

        return $short === '/projects/' . rawurlencode($this->hosted->projectId->value) . $operation;
    }

    /**
     * Limits the proxy to the API, the login providers and the OAuth issuer of the own project.
     *
     * @return array{bool, bool} whether the path passes, and whether it names another issuer
     */
    private function allowed(string $raw, string $path): array
    {
        $project = $this->hosted->projectId->value;
        // A dot segment or an encoded separator could leave the allowed paths.
        $clean = stripos($raw, '%2f') === false && preg_match('#//|/\.{1,2}(/|$)|\\\\#', $path) !== 1;
        if (str_starts_with($path, self::WELL_KNOWN_PATH)) {
            $ok = $clean && substr($path, strlen(self::WELL_KNOWN_PATH)) === $project;

            return [$ok, !$ok];
        }
        if (!str_starts_with($path, self::PATH . '/')) {
            return [false, false];
        }
        $rest = substr($path, strlen(self::PATH));
        $issuer = preg_replace('#^/\.well-known/(oauth-authorization-server|openid-configuration)#', '', $rest) ?? $rest;
        // An escaped form of oauth or .well-known cannot be shown to be the issuer.
        $head = explode('/', substr($raw, strlen(self::PATH) + 1), 2)[0];
        $plain = rawurldecode($head);
        if ($plain !== $head && in_array(strtolower($plain), ['oauth', '.well-known'], true)) {
            return [false, true];
        }
        if ($issuer === '/oauth' || str_starts_with($issuer, '/oauth/')) {
            $own = '/oauth/' . $project;
            $ok = $clean && ($issuer === $own || str_starts_with($issuer, $own . '/'));

            return [$ok, !$ok];
        }

        return [$clean && (str_starts_with($rest, '/api/v1/') || str_starts_with($rest, '/idp/')), false];
    }

    private function needsSecret(ServerRequestInterface $request, string $upstream, \Uri\Rfc3986\Uri $app): bool
    {
        if ($request->getMethod() !== 'POST' || !$this->isSession($upstream, '/sessions/exchange')) {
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

        return $uri !== null && strcasecmp((string) $uri->getRawHost(), (string) $app->getRawHost()) === 0
            && ZitadelReturnTo::port($uri) === ZitadelReturnTo::port($app);
    }
}
