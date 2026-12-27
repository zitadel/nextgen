<?php

declare(strict_types=1);

namespace Zitadel\Auth\Symfony;

use Nyholm\Psr7\Factory\Psr17Factory;
use Nyholm\Psr7\ServerRequest;
use Psr\Http\Message\ResponseInterface;
use Psr\Http\Message\ServerRequestInterface;
use Symfony\Bridge\PsrHttpMessage\Factory\HttpFoundationFactory;
use Symfony\Bridge\PsrHttpMessage\Factory\PsrHttpFactory;
use Symfony\Component\HttpFoundation\Cookie;
use Symfony\Component\HttpFoundation\Request;
use Symfony\Component\HttpFoundation\Response;
use Zitadel\Auth\Dialect\ZitadelPrincipal;
use Zitadel\Auth\Session\ZitadelCookie;
use Zitadel\Auth\Session\ZitadelSessions;
use Zitadel\Auth\Session\ZitadelUserSession;

/**
 * Converts between the requests and responses of Symfony and of PSR-7.
 *
 * The session and the principal travel in the request attributes named by their classes.
 *
 * @internal
 */
final readonly class ZitadelRequestAdapter
{
    /** The request attribute with the headers that the response of a proven request gets. */
    public const string PROOF_HEADERS = '_zitadel_proof_headers';

    public function __construct(private Psr17Factory $factory) {}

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
        // The bridge of Symfony sorts the query, which would break a signature over the request.
        // So its request is used only for the body and the form fields.
        $whole = new PsrHttpFactory($this->factory, $this->factory, $this->factory, $this->factory)->createRequest($request);

        return $this->toPsr($request)
            ->withBody($whole->getBody())
            ->withParsedBody($whole->getParsedBody())
            ->withUploadedFiles($whole->getUploadedFiles());
    }

    /** @param bool $streamed for a response whose body must not be buffered, such as an event stream */
    public function toSymfony(ResponseInterface $response, bool $streamed = false): Response
    {
        return new HttpFoundationFactory()->createResponse($response, $streamed);
    }

    /**
     * Sets the cookies of the library. A cookie that the application already set, such as the one
     * that ends a session, wins.
     *
     * @param list<ZitadelCookie> $cookies
     */
    public function addCookies(array $cookies, Response $response): void
    {
        // A response that writes a cookie of a session is kept by no cache.
        if ($cookies !== []) {
            $response->headers->set('Cache-Control', 'private, no-store');
        }
        $set = array_map(static fn(Cookie $cookie): string => $cookie->getName(), $response->headers->getCookies());
        foreach ($cookies as $cookie) {
            if (!in_array($cookie->name, $set, true)) {
                $response->headers->setCookie(Cookie::fromString($cookie->toHeader()));
            }
        }
    }
}
