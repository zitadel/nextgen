<?php

declare(strict_types=1);

use Symfony\Component\Routing\Loader\Configurator\RoutingConfigurator;
use Zitadel\Auth\Middleware\ZitadelRouteHandler;
use Zitadel\Auth\Proxy\ZitadelHostedProxy;
use Zitadel\Auth\Symfony\Controller\ZitadelRouteController;

// The routes of web login. Import them in the application.
return static function (RoutingConfigurator $routes): void {
    $routes->add('zitadel_login', ZitadelRouteHandler::LOGIN)->controller(ZitadelRouteController::class);
    $routes->add('zitadel_callback', '%zitadel.callback_path%')->controller(ZitadelRouteController::class);
    $routes->add('zitadel_logout', ZitadelRouteHandler::LOGOUT)->controller(ZitadelRouteController::class)->methods(['POST']);
    $routes->add('zitadel_logout_callback', ZitadelRouteHandler::LOGOUT_RETURN)->controller(ZitadelRouteController::class);
    $routes->add('zitadel_backchannel_logout', ZitadelRouteHandler::BACK_CHANNEL)->controller(ZitadelRouteController::class);
    $routes->add('zitadel_proxy', ZitadelHostedProxy::PATH . '/{path}')
        ->controller(ZitadelRouteController::class)->requirements(['path' => '.*']);
    $routes->add('zitadel_proxy_metadata', ZitadelHostedProxy::WELL_KNOWN_PATH . '{project}')
        ->controller(ZitadelRouteController::class);
};
