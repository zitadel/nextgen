<?php

declare(strict_types=1);

use Symfony\Component\Routing\Loader\Configurator\RoutingConfigurator;
use Zitadel\Auth\Symfony\Controller\ZitadelResourceMetadataController;

// The protected resource metadata of `zitadel.resources`. Import it in an application with an API.
return static function (RoutingConfigurator $routes): void {
    $routes->add('zitadel_resource_metadata', '/.well-known/oauth-protected-resource{path}')
        ->controller(ZitadelResourceMetadataController::class)->requirements(['path' => '(/.*)?'])->defaults(['path' => ''])
        ->methods(['GET']);
};
