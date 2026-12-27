<?php

declare(strict_types=1);

namespace Zitadel\Auth\Laravel;

use GuzzleHttp\Psr7\HttpFactory;
use GuzzleHttp\Psr7\Response as PsrResponse;
use GuzzleHttp\Psr7\ServerRequest;
use GuzzleHttp\Psr7\Utils;
use Illuminate\Http\Request;
use Psr\Http\Message\ResponseInterface;
use Psr\Http\Message\ServerRequestInterface;
use Psr\Http\Server\MiddlewareInterface;
use Psr\Http\Server\RequestHandlerInterface;
use Symfony\Bridge\PsrHttpMessage\Factory\HttpFoundationFactory;
use Symfony\Bridge\PsrHttpMessage\Factory\PsrHttpFactory;
use Symfony\Component\HttpFoundation\Cookie;
use Symfony\Component\HttpFoundation\Response;
use Zitadel\Auth\Dialect\ZitadelPrincipal;
use Zitadel\Auth\Session\ZitadelSessions;
use Zitadel\Auth\Session\ZitadelUserSession;

/**
 * Converts between the requests and responses of Laravel and of PSR-7.
 *
 * The session and the principal travel in the request attributes named by their classes. A session
 * attribute that is `null` says that the request was checked and holds no session.
 *
 * @internal
 */
final readonly class ZitadelRequestAdapter
{
    /** A request without its body, for the parts that read the head only. */
    public function toPsr(Request $request): ServerRequestInterface
    {
        $headers = [];
        foreach ($request->headers->all() as $name => $values) {
            $headers[(string) $name] = array_values(array_filter($values, is_string(...)));
        }
        // `getUri()` of Symfony sorts the query, so the address is built from the raw parts.
        $query = $request->server->get('QUERY_STRING');
        $address = $request->getSchemeAndHttpHost() . $request->getBaseUrl() . $request->getPathInfo()
            . (is_string($query) && $query !== '' ? '?' . str_replace('#', '%23', $query) : '');
        $psr = new ServerRequest($request->getMethod(), $address, $headers, null, '1.1', $request->server->all())
            ->withCookieParams($request->cookies->all())
            ->withQueryParams($request->query->all());
        foreach ([ZitadelUserSession::class, ZitadelPrincipal::class, ZitadelSessions::CHECKED] as $name) {
            $value = $request->attributes->get($name);
            if ($value !== null) {
                $psr = $psr->withAttribute($name, $value);
            }
        }

        return $psr;
    }

    /** The whole request, for the parts that read a body. */
    public function toPsrWithBody(Request $request): ServerRequestInterface
    {
        $factory = new HttpFactory();
        $whole = new PsrHttpFactory($factory, $factory, $factory, $factory)->createRequest($request);

        return $this->toPsr($request)
            ->withBody($whole->getBody())
            ->withParsedBody($whole->getParsedBody())
            ->withUploadedFiles($whole->getUploadedFiles());
    }

    public function toLaravel(ResponseInterface $response): Response
    {
        return new HttpFoundationFactory()->createResponse($response);
    }

    /**
     * Runs a PSR-15 middleware around the rest of a Laravel pipeline. The response of Laravel is
     * never converted, so streams and files stay as they are. The middleware gets the body, so
     * that a proof over it can be checked.
     *
     * @param \Closure(Request): Response $next
     */
    public function through(MiddlewareInterface $middleware, Request $request, \Closure $next): Response
    {
        $handler = new class ($request, $next) implements RequestHandlerInterface {
            public ?Response $response = null;

            /** @param \Closure(Request): Response $next */
            public function __construct(private readonly Request $request, private readonly \Closure $next) {}

            #[\Override]
            public function handle(ServerRequestInterface $request): ResponseInterface
            {
                $this->request->attributes->set(ZitadelUserSession::class, $request->getAttribute(ZitadelUserSession::class));
                foreach ([ZitadelPrincipal::class, ZitadelSessions::CHECKED] as $name) {
                    $value = $request->getAttribute($name);
                    if ($value !== null) {
                        $this->request->attributes->set($name, $value);
                    }
                }
                $this->response = ($this->next)($this->request);

                return new PsrResponse();
            }
        };
        // A stream of its own, so nothing is read into memory unless the middleware reads it.
        $read = $this->toPsr($request)->withBody(Utils::streamFor($request->getContent(true)));
        $added = $middleware->process($read, $handler);
        if ($handler->response === null) {
            return $this->toLaravel($added);
        }
        $this->add($added, $handler->response);

        return $handler->response;
    }

    /** A cookie that the application already set, such as the one that ends a session, wins. */
    private function add(ResponseInterface $added, Response $response): void
    {
        $set = array_map(static fn(Cookie $cookie): string => $cookie->getName(), $response->headers->getCookies());
        foreach ($added->getHeaders() as $name => $values) {
            if (strcasecmp((string) $name, 'Set-Cookie') !== 0) {
                $response->headers->set((string) $name, array_values($values));
                continue;
            }
            foreach ($values as $value) {
                $cookie = Cookie::fromString($value);
                if (!in_array($cookie->getName(), $set, true)) {
                    $response->headers->setCookie($cookie);
                }
            }
        }
    }
}
