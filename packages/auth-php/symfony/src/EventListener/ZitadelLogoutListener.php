<?php

declare(strict_types=1);

namespace Zitadel\Auth\Symfony\EventListener;

use Symfony\Component\EventDispatcher\EventSubscriberInterface;
use Symfony\Component\Security\Http\Event\LogoutEvent;
use Zitadel\Auth\Middleware\ZitadelRouteHandler;
use Zitadel\Auth\Symfony\ZitadelRequestAdapter;
use Zitadel\Auth\ZitadelAuth;

/**
 * Serves the logout of the firewall: the library ends the session, and the browser goes on to
 * ZITADEL. Set `logout.path` of the firewall to `logout` next to the callback.
 *
 * @internal
 */
final readonly class ZitadelLogoutListener implements EventSubscriberInterface
{
    public function __construct(private ZitadelAuth $auth, private ZitadelRequestAdapter $adapter, private string $callbackPath = '/auth/callback') {}

    /** @return array<string, array{string, int}> */
    #[\Override]
    public static function getSubscribedEvents(): array
    {
        // Before the listener of Symfony that redirects to `logout.target`.
        return [LogoutEvent::class => ['onLogout', 128]];
    }

    public function onLogout(LogoutEvent $event): void
    {
        $request = $event->getRequest();
        if (rtrim($request->getPathInfo(), '/') !== ZitadelRouteHandler::base($this->callbackPath) . 'logout') {
            return;
        }
        $psr = $this->adapter->toPsrWithBody($request);
        if ($this->auth->hosted) {
            $psr = $psr->withUri($psr->getUri()->withPath(ZitadelRouteHandler::LOGOUT));
        }
        $response = $this->auth->routes()->handle($psr);
        $event->setResponse($this->adapter->toSymfony($response));
    }
}
