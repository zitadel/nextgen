<?php

declare(strict_types=1);

namespace Zitadel\Auth\Symfony\EventListener;

use Symfony\Component\EventDispatcher\EventSubscriberInterface;
use Symfony\Component\HttpFoundation\Request;
use Symfony\Component\HttpFoundation\Response;
use Symfony\Component\HttpKernel\Event\RequestEvent;
use Symfony\Component\HttpKernel\Event\ResponseEvent;
use Symfony\Component\HttpKernel\KernelEvents;
use Zitadel\Auth\Dialect\ZitadelPrincipal;
use Zitadel\Auth\Failure\ZitadelTemporaryException;
use Zitadel\Auth\Failure\ZitadelTokenInvalidException;
use Zitadel\Auth\Middleware\ZitadelRouteHandler;
use Zitadel\Auth\Proxy\ZitadelHostedProxy;
use Zitadel\Auth\Session\ZitadelSessions;
use Zitadel\Auth\Session\ZitadelUserSession;
use Zitadel\Auth\Symfony\ZitadelRequestAdapter;
use Zitadel\Auth\ZitadelAuth;

/**
 * Loads and renews the session before the firewall runs, and writes its cookies on the response. It
 * also writes the headers of a proof that an authenticator accepted.
 *
 * It runs for every request with a session cookie, also on public pages and behind a lazy
 * firewall: a renewal that came after the response would lose the new refresh token.
 *
 * @internal
 */
final readonly class ZitadelSessionListener implements EventSubscriberInterface
{
    private const string COOKIES = '_zitadel_cookies';

    /**
     * @param \Closure(): ZitadelAuth $auth
     * @param bool $ownSource an own session source can use cookies of any name
     */
    public function __construct(
        private \Closure $auth,
        private ZitadelRequestAdapter $adapter,
        private string $callbackPath = '/auth/callback',
        private bool $ownSource = false,
    ) {}

    /** @return array<string, array{string, int}> */
    #[\Override]
    public static function getSubscribedEvents(): array
    {
        // After the router (32) and before the firewall (8).
        return [KernelEvents::REQUEST => ['onRequest', 16], KernelEvents::RESPONSE => ['onResponse', 0]];
    }

    public function onRequest(RequestEvent $event): void
    {
        if (!$event->isMainRequest()) {
            return;
        }
        $request = $event->getRequest();
        $request->attributes->remove(ZitadelUserSession::class);
        $request->attributes->remove(ZitadelPrincipal::class);
        $request->attributes->remove(ZitadelSessions::CHECKED);
        $path = rtrim($request->getPathInfo(), '/');
        // The library loads the session on its own routes, and a renewal there would undo a logout.
        $logout = $path === ZitadelRouteHandler::base($this->callbackPath) . 'logout' && $request->getMethod() === 'POST';
        if (!$logout && $this->isOwnRoute($path)) {
            return;
        }
        if (!$this->mayHoldSession($request)) {
            return;
        }
        $auth = ($this->auth)();
        // In the hosted mode a logout asks ZITADEL for no session first, so that it works when
        // ZITADEL does not answer.
        if ($auth->hosted ? $logout : $auth->config->redirectUrl === null) {
            return;
        }
        try {
            // A logout reads only, so that the listeners of the logout know the user.
            [$session, $cookies] = $logout
                ? [$auth->sessions->load($this->adapter->toPsr($request)), []]
                : $auth->sessions->fresh($this->adapter->toPsr($request));
        } catch (ZitadelTemporaryException $e) {
            if (!$auth->hosted) {
                $event->setResponse(new Response('', 503, ['Retry-After' => '5']));

                return;
            }
            // A public page renders without a verdict, and the login page guard answers 503.
            $request->attributes->set(ZitadelSessions::CHECKED, [$auth->sessions, $e]);

            return;
        }
        if ($auth->hosted) {
            $request->attributes->set(ZitadelSessions::CHECKED, [$auth->sessions, true]);
        }
        $request->attributes->set(self::COOKIES, $cookies);
        if ($session === null) {
            return;
        }
        $request->attributes->set(ZitadelUserSession::class, $session);
        try {
            $session->accessToken();
            $request->attributes->set(ZitadelPrincipal::class, $session->principal($auth->options->dialect));
        } catch (ZitadelTokenInvalidException|ZitadelTemporaryException) {
            // A session without a readable caller is no login.
        }
    }

    public function onResponse(ResponseEvent $event): void
    {
        $headers = $event->getRequest()->attributes->get(ZitadelRequestAdapter::PROOF_HEADERS);
        foreach (is_array($headers) ? $headers : [] as $name => $value) {
            if (is_string($value) || is_array($value)) {
                $event->getResponse()->headers->set((string) $name, array_values(array_filter((array) $value, is_string(...))));
            }
        }
        $cookies = $event->getRequest()->attributes->get(self::COOKIES);
        if (!$event->isMainRequest() || !is_array($cookies)) {
            return;
        }
        $this->adapter->addCookies(
            array_values(array_filter($cookies, static fn(mixed $c): bool => $c instanceof \Zitadel\Auth\Session\ZitadelCookie)),
            $event->getResponse(),
        );
    }

    private function isOwnRoute(string $path): bool
    {
        $base = ZitadelRouteHandler::base($this->callbackPath);
        $own = [
            $base . 'login',
            $base . 'logout',
            $base . 'logout/callback',
            $base . 'backchannel-logout',
            $this->callbackPath,
        ];

        return in_array($path, $own, true) || str_starts_with($path, ZitadelHostedProxy::PATH . '/')
            || str_starts_with($path, ZitadelHostedProxy::WELL_KNOWN_PATH);
    }

    /** Without a cookie of a session nothing is resolved, so a health check needs no settings. */
    private function mayHoldSession(Request $request): bool
    {
        return $this->ownSource || array_any(
            array_keys($request->cookies->all()),
            static fn(int|string $name): bool => preg_match('/zitadel[-_]session/', (string) $name) === 1,
        );
    }
}
