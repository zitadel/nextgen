<?php

declare(strict_types=1);

namespace Zitadel\Auth\Middleware;

use Psr\Http\Message\ResponseInterface;
use Psr\Http\Message\ServerRequestInterface;
use Psr\Http\Server\RequestHandlerInterface;
use Zitadel\Auth\Failure\ZitadelAuthException;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Failure\ZitadelProblem;
use Zitadel\Auth\Failure\ZitadelTemporaryException;
use Zitadel\Auth\Identifier\ZitadelResourceUrl;
use Zitadel\Auth\Identifier\ZitadelTeamId;
use Zitadel\Auth\Login\ZitadelLogin;
use Zitadel\Auth\Login\ZitadelLoginStartOptions;
use Zitadel\Auth\Logout\ZitadelLogout;
use Zitadel\Auth\Logout\ZitadelLogoutReceiverInterface;
use Zitadel\Auth\Logout\ZitadelLogoutStartOptions;
use Zitadel\Auth\Port\ZitadelHttp;
use Zitadel\Auth\Proxy\ZitadelHostedProxy;
use Zitadel\Auth\Session\ZitadelCookie;

/**
 * The login and logout routes.
 */
final readonly class ZitadelRouteHandler implements RequestHandlerInterface
{
    public const string LOGIN = '/auth/login';
    public const string LOGOUT = '/auth/logout';
    public const string LOGOUT_RETURN = '/auth/logout/callback';
    public const string BACK_CHANNEL = '/auth/backchannel-logout';

    /** @param array<string, ZitadelLogoutReceiverInterface> $receivers by their whole path */
    public function __construct(
        private ZitadelLogin $login,
        private ZitadelLogout $logout,
        private ZitadelHttp $http,
        private string $callbackPath = '/auth/callback',
        private array $receivers = [],
        private ?RequestHandlerInterface $proxy = null,
    ) {
        foreach (array_keys($receivers) as $path) {
            // Paths are matched as they are, so a pattern would never match.
            if (preg_match('#^/[^{}?\#\s]*$#D', $path) !== 1) {
                throw new ZitadelConfigInvalidException('logoutReceivers', 'needs an absolute path for each receiver');
            }
        }
    }

    #[\Override]
    public function handle(ServerRequestInterface $request): ResponseInterface
    {
        $path = rtrim($request->getUri()->getPath(), '/');
        $raw = $request->getUri()->getPath();
        if (
            $this->proxy !== null
            && (str_starts_with($raw, ZitadelHostedProxy::PATH . '/') || str_starts_with($raw, '/.well-known/oauth-authorization-server' . ZitadelHostedProxy::PATH . '/'))
        ) {
            return $this->proxy->handle($request);
        }
        // With the hosted login, the web components log the user in.
        if ($this->proxy !== null && in_array($path, [self::LOGIN, $this->callbackPath, self::LOGOUT_RETURN], true)) {
            return $this->http->responseFactory->createResponse(404);
        }
        if (isset($this->receivers[$path])) {
            return $this->receivers[$path]->receive($request);
        }
        if (!in_array($path, [self::LOGIN, $this->callbackPath, self::LOGOUT, self::LOGOUT_RETURN], true)) {
            return $this->http->responseFactory->createResponse(404);
        }
        // Logout changes state, so a link or an image on another site must not start it.
        $allowed = $path === self::LOGOUT ? 'POST' : 'GET';
        if ($request->getMethod() !== $allowed) {
            return $this->http->responseFactory->createResponse(405)->withHeader('Allow', $allowed);
        }
        if ($path === self::LOGOUT && self::crossSite($request)) {
            return $this->http->responseFactory->createResponse(403);
        }
        try {
            return $this->serve($path, $request);
        } catch (ZitadelAuthException $e) {
            $status = $e->errorCode->httpStatus();
            $response = new ZitadelProblem('about:blank', 'Authentication failed', $status, code: $e->errorCode)
                ->toResponse($this->http->responseFactory, $this->http->streamFactory)
                ->withHeader('Cache-Control', 'no-store');

            return $e instanceof ZitadelTemporaryException ? $response->withHeader('Retry-After', '5') : $response;
        }
    }

    /** True when the browser says that a page of another origin sent the request. */
    private static function crossSite(ServerRequestInterface $request): bool
    {
        $site = $request->getHeaderLine('Sec-Fetch-Site');
        if ($site !== '') {
            return $site !== 'same-origin' && $site !== 'none';
        }
        $origin = $request->getHeaderLine('Origin');
        if ($origin === '') {
            return false;
        }
        $uri = \Uri\Rfc3986\Uri::parse($origin);
        $host = $request->getHeaderLine('Host');
        $host = $host !== '' ? $host : $request->getUri()->getAuthority();

        return $uri === null || strcasecmp(
            $uri->getRawHost() . ($uri->getPort() === null ? '' : ':' . $uri->getPort()),
            $host,
        ) !== 0;
    }

    private function serve(string $path, ServerRequestInterface $request): ResponseInterface
    {
        $responses = $this->http->responseFactory;
        $returnTo = $request->getQueryParams()['return_to'] ?? null;
        $returnTo = is_string($returnTo) ? $returnTo : null;
        if ($path === self::LOGIN) {
            $query = $request->getQueryParams();
            $team = $query['team'] ?? null;
            $hint = $query['login_hint'] ?? null;
            $resource = $query['resource'] ?? null;
            $options = new ZitadelLoginStartOptions(
                $returnTo,
                team: is_string($team) && $team !== '' ? new ZitadelTeamId($team) : null,
                loginHint: is_string($hint) ? $hint : null,
                resources: is_string($resource) && $resource !== '' ? [new ZitadelResourceUrl($resource)] : [],
            );

            return $this->login->start($options, $request)->toResponse($responses);
        }
        if ($path === self::LOGOUT) {
            $body = $request->getParsedBody();
            $posted = is_array($body) ? ($body['return_to'] ?? null) : null;
            $options = new ZitadelLogoutStartOptions(is_string($posted) ? $posted : $returnTo, revokeTokens: true);

            return $this->logout->start($request, $options)->toResponse($responses)->withStatus(303);
        }
        if ($path === self::LOGOUT_RETURN) {
            return $this->logout->finish($request)->toResponse($responses)->withStatus(303);
        }
        $result = $this->login->finish($request);

        return ZitadelCookie::apply($result->cookies, $responses->createResponse(303)
            ->withHeader('Location', $result->returnTo->toString())
            ->withHeader('Cache-Control', 'no-store'));
    }
}
