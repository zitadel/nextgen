<?php

declare(strict_types=1);

namespace Zitadel\Auth\Middleware;

use Psr\Http\Message\ResponseInterface;
use Psr\Http\Message\ServerRequestInterface;
use Psr\Http\Server\RequestHandlerInterface;
use Zitadel\Auth\Failure\ZitadelAuthException;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Failure\ZitadelTemporaryException;
use Zitadel\Auth\Identifier\ZitadelResourceUrl;
use Zitadel\Auth\Identifier\ZitadelTeamId;
use Zitadel\Auth\Internal\CrossSite;
use Zitadel\Auth\Login\ZitadelLogin;
use Zitadel\Auth\Login\ZitadelLoginStartOptions;
use Zitadel\Auth\Logout\ZitadelLogout;
use Zitadel\Auth\Logout\ZitadelLogoutReceiverInterface;
use Zitadel\Auth\Logout\ZitadelLogoutStartOptions;
use Zitadel\Auth\Port\ZitadelHttpClient;
use Zitadel\Auth\Proxy\ZitadelHostedProxy;
use Zitadel\Auth\Session\ZitadelCookie;
use Zitadel\Auth\Session\ZitadelSessions;

/**
 * The login and logout routes.
 *
 * @internal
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
        private ZitadelHttpClient $http,
        private string $callbackPath = '/auth/callback',
        private array $receivers = [],
        private ?RequestHandlerInterface $proxy = null,
        private ?\Uri\Rfc3986\Uri $app = null,
        private ?ZitadelSessions $sessions = null,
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
        // The other routes are next to the callback. The hosted login has fixed ones.
        $base = self::base($this->proxy === null ? $this->callbackPath : '');
        $method = $request->getMethod();
        // Logout changes state, so a link or an image on another site must not start it.
        $route = match (true) {
            // The logout callback can share the last segment, so it is matched first.
            $this->proxy === null && $path === $base . 'logout/callback' && $method === 'GET' => self::LOGOUT_RETURN,
            $this->proxy === null && $path === $this->callbackPath && $method === 'GET' => 'callback',
            $this->proxy === null && $path === $base . 'login' && $method === 'GET' => self::LOGIN,
            $path === $base . 'logout' && $method === 'POST' => self::LOGOUT,
            default => null,
        };
        if ($route === null) {
            return isset($this->receivers[$path])
                ? $this->receivers[$path]->receive($request)
                : $this->http->responseFactory->createResponse(404);
        }
        if ($route === self::LOGOUT && $this->crossSite($request)) {
            return $this->http->responseFactory->createResponse(403);
        }
        try {
            return $this->serve($route, $request);
        } catch (ZitadelAuthException $e) {
            $response = $this->text($e->errorCode->httpStatus(), $e->errorCode->value);

            return $e instanceof ZitadelTemporaryException ? $response->withHeader('Retry-After', '5') : $response;
        }
    }

    /**
     * The folder of the callback, which holds the other routes.
     *
     * @internal
     */
    public static function base(string $callbackPath): string
    {
        $end = strrpos($callbackPath, '/');

        return $end === false ? '/auth/' : substr($callbackPath, 0, $end + 1);
    }

    private function crossSite(ServerRequestInterface $request): bool
    {
        return $this->app === null
            ? CrossSite::sent($request, $this->sessions?->host($request))
            : CrossSite::foreign($request, $this->app);
    }

    private function text(int $status, string $code): ResponseInterface
    {
        return $this->http->responseFactory->createResponse($status)
            ->withHeader('Cache-Control', 'no-store')
            ->withBody($this->http->streamFactory->createStream($code));
    }

    /** The first value of a parameter, as a browser reads a query. */
    private static function first(ServerRequestInterface $request, string $name): ?string
    {
        foreach (explode('&', $request->getUri()->getQuery()) as $pair) {
            [$key, $value] = [...explode('=', $pair, 2), ''];
            if (urldecode($key) === $name) {
                return urldecode($value);
            }
        }
        $given = $request->getQueryParams()[$name] ?? null;

        return is_string($given) ? $given : null;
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
            $resource = self::first($request, 'resource');
            try {
                $resources = $resource === null ? [] : [new ZitadelResourceUrl($resource)];
            } catch (ZitadelConfigInvalidException) {
                // The visitor wrote the address, so it is no fault of the application.
                return $this->text(400, 'config_invalid');
            }
            $options = new ZitadelLoginStartOptions(
                $returnTo,
                team: is_string($team) && $team !== '' ? new ZitadelTeamId($team) : null,
                loginHint: is_string($hint) ? $hint : null,
                resources: $resources,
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
