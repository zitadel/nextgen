<?php

declare(strict_types=1);

use Symfony\Component\Routing\Loader\Configurator\RoutingConfigurator;
use Zitadel\Auth\Proxy\ZitadelHostedProxy;
use Zitadel\Auth\Symfony\Controller\ZitadelRouteController;

// The routes of web login. Import them in the application.
return static function (RoutingConfigurator $routes): void {
    $routes->add('zitadel_login', '%zitadel.route_base%login')->controller(ZitadelRouteController::class);
    $routes->add('zitadel_callback', '%zitadel.callback_path%')->controller(ZitadelRouteController::class);
    $routes->add('zitadel_logout', '%zitadel.route_base%logout')->controller(ZitadelRouteController::class)->methods(['POST']);
    $routes->add('zitadel_logout_callback', '%zitadel.route_base%logout/callback')->controller(ZitadelRouteController::class);
    $routes->add('zitadel_backchannel_logout', '%zitadel.route_base%backchannel-logout')->controller(ZitadelRouteController::class);
    $routes->add('zitadel_proxy', ZitadelHostedProxy::PATH . '/{path}')
        ->controller(ZitadelRouteController::class)->requirements(['path' => '.*']);
    $routes->add('zitadel_proxy_metadata', ZitadelHostedProxy::WELL_KNOWN_PATH . '{project}')
        ->controller(ZitadelRouteController::class);
};
