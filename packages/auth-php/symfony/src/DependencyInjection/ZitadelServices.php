<?php

declare(strict_types=1);

namespace Zitadel\Auth\Symfony\DependencyInjection;

use Mcp\Server\Capability\RegistryInterface;
use Nyholm\Psr7\Factory\Psr17Factory;
use Symfony\Component\DependencyInjection\ContainerBuilder;
use Symfony\Component\DependencyInjection\Loader\Configurator\ContainerConfigurator;
use Symfony\Component\DependencyInjection\Loader\Configurator\ReferenceConfigurator;

use function Symfony\Component\DependencyInjection\Loader\Configurator\service;
use function Symfony\Component\DependencyInjection\Loader\Configurator\service_closure;
use function Symfony\Component\DependencyInjection\Loader\Configurator\tagged_iterator;

use Symfony\Component\HttpClient\Psr18Client;
use Zitadel\Auth\Authorize\ZitadelAuthorizeStepInterface;
use Zitadel\Auth\Login\ZitadelLoginHookInterface;
use Zitadel\Auth\Middleware\ZitadelRouteHandler;
use Zitadel\Auth\Permission\ZitadelDeciderInterface;
use Zitadel\Auth\Port\ZitadelCacheInterface;
use Zitadel\Auth\Port\ZitadelLockerInterface;
use Zitadel\Auth\Proof\ZitadelReplayGuard;
use Zitadel\Auth\Resource\ZitadelProtectedResource;
use Zitadel\Auth\Symfony\Command\ZitadelCheckCommand;
use Zitadel\Auth\Symfony\Controller\ZitadelResourceMetadataController;
use Zitadel\Auth\Symfony\Controller\ZitadelRouteController;
use Zitadel\Auth\Symfony\EventListener\ZitadelLogoutListener;
use Zitadel\Auth\Symfony\EventListener\ZitadelSessionListener;
use Zitadel\Auth\Symfony\Mcp\ZitadelMcpEndpointFactory;
use Zitadel\Auth\Symfony\Port\ZitadelSymfonyCache;
use Zitadel\Auth\Symfony\Port\ZitadelSymfonyLocker;
use Zitadel\Auth\Symfony\Port\ZitadelSymfonySessionStore;
use Zitadel\Auth\Symfony\Security\ZitadelAccessDeniedHandler;
use Zitadel\Auth\Symfony\Security\ZitadelBearerAuthenticator;
use Zitadel\Auth\Symfony\Security\ZitadelPermissions;
use Zitadel\Auth\Symfony\Security\ZitadelSessionAuthenticator;
use Zitadel\Auth\Symfony\Security\ZitadelUserFactory;
use Zitadel\Auth\Symfony\Security\ZitadelUserFactoryInterface;
use Zitadel\Auth\Symfony\Security\ZitadelVoter;
use Zitadel\Auth\Symfony\ZitadelAuthFactory;
use Zitadel\Auth\Symfony\ZitadelPrincipalResolver;
use Zitadel\Auth\Symfony\ZitadelRequestAdapter;
use Zitadel\Auth\Webhook\ZitadelWebhookVerifier;
use Zitadel\Auth\ZitadelAuth;

/**
 * The services of the bundle, built from the checked configuration.
 *
 * @internal
 */
final class ZitadelServices
{
    /** Services of this class in the application are added to every login. */
    private const array TAGS = [
        ZitadelLoginHookInterface::class => 'zitadel.login_hook',
        ZitadelAuthorizeStepInterface::class => 'zitadel.authorize_step',
    ];

    /** @param array<array-key, mixed> $config */
    public static function register(array $config, ContainerConfigurator $container, ContainerBuilder $builder): void
    {
        foreach (self::TAGS as $interface => $tag) {
            $builder->registerForAutoconfiguration($interface)->addTag($tag);
        }
        $container->parameters()->set('zitadel.callback_path', self::text($config, 'callback_path'));
        // The other routes of the library are next to the callback.
        $container->parameters()->set('zitadel.route_base', ZitadelRouteHandler::base(self::text($config, 'callback_path')));
        $services = $container->services();
        $services->defaults()->autowire(false)->autoconfigure(false);

        // The client must not follow redirects and must have a time limit.
        $client = self::optional($config, 'http_client');
        if ($client === null) {
            $services->set('zitadel.http_client.inner')
                ->class(\Symfony\Contracts\HttpClient\HttpClientInterface::class)
                ->factory(ZitadelAuthFactory::httpClient(...))
                ->args([array_intersect_key($config, array_flip(['project_id', 'client_id', 'proxy_timeout']))]);
            $services->set('zitadel.client', Psr18Client::class)->args([service('zitadel.http_client.inner')]);
        } else {
            $services->alias('zitadel.client', $client);
        }
        $services->set('zitadel.psr17', Psr17Factory::class);

        $services->set(ZitadelCacheInterface::class, ZitadelSymfonyCache::class)
            ->args([service(self::text($config, 'cache')), service(ZitadelLockerInterface::class)]);
        $lock = self::optional($config, 'lock');
        $services->set(ZitadelLockerInterface::class)
            ->class(ZitadelLockerInterface::class)
            ->factory([ZitadelSymfonyLocker::class, 'create'])
            ->args([$lock === null ? service('lock.factory')->nullOnInvalid() : service($lock)]);
        $services->set(ZitadelSymfonySessionStore::class)
            ->args([service(self::text($config, 'cache')), service(ZitadelLockerInterface::class)]);

        // Signed messages are remembered in a pool that outlives the request.
        $services->set('zitadel.replay_cache', ZitadelSymfonyCache::class)
            ->args([service(self::optional($config, 'replay_cache') ?? self::text($config, 'cache')), service(ZitadelLockerInterface::class)]);
        $services->set(ZitadelReplayGuard::class)->args([service('zitadel.replay_cache')])->public();
        $webhook = is_array($config['webhook'] ?? null) ? $config['webhook'] : [];
        if (($webhook['signing_key'] ?? null) !== null) {
            $services->set(ZitadelWebhookVerifier::class)
                ->factory(ZitadelAuthFactory::webhook(...))
                ->args([service(ZitadelAuth::class), service('zitadel.replay_cache'), $webhook['signing_key'], $webhook['tolerance'] ?? 300, self::reference($webhook, 'decrypter')])
                ->public();
        }

        $userFactory = self::optional($config, 'user_factory');
        if ($userFactory === null) {
            $services->set(ZitadelUserFactoryInterface::class, ZitadelUserFactory::class);
        } else {
            $services->alias(ZitadelUserFactoryInterface::class, $userFactory);
        }

        $services->set(ZitadelAuth::class)
            ->factory(ZitadelAuthFactory::create(...))
            ->args([
                array_intersect_key($config, array_flip(ZitadelAuthFactory::SETTINGS)),
                self::text($config, 'callback_path'),
                service('zitadel.client'),
                service('zitadel.psr17'),
                service(ZitadelCacheInterface::class),
                service(ZitadelLockerInterface::class),
                service('logger')->nullOnInvalid(),
                self::reference($config, 'options'),
                self::reference($config, 'session_source'),
                self::reference($config, 'session_store'),
                self::decider($config, $services),
                tagged_iterator('zitadel.login_hook'),
                tagged_iterator('zitadel.authorize_step'),
            ])
            ->public();

        $services->set(ZitadelRequestAdapter::class)->args([service('zitadel.psr17')]);
        $services->set(ZitadelPrincipalResolver::class)
            ->args([service('security.token_storage')])
            ->tag('controller.argument_value_resolver', ['priority' => 150]);
        $services->set(ZitadelSessionListener::class)
            ->args([
                service_closure(ZitadelAuth::class),
                service(ZitadelRequestAdapter::class),
                self::text($config, 'callback_path'),
                self::optional($config, 'session_source') !== null || self::optional($config, 'options') !== null,
            ])
            ->tag('kernel.event_subscriber');
        $services->set(ZitadelLogoutListener::class)
            ->args([service(ZitadelAuth::class), service(ZitadelRequestAdapter::class), self::text($config, 'callback_path')])
            ->tag('kernel.event_subscriber');

        $services->set('zitadel.authenticator.session', ZitadelSessionAuthenticator::class)
            ->args([
                service(ZitadelAuth::class),
                service(ZitadelRequestAdapter::class),
                service(ZitadelUserFactoryInterface::class),
                service('security.helper'),
                self::text($config, 'callback_path'),
            ]);

        $assurances = is_array($config['assurances'] ?? null) ? $config['assurances'] : [];
        $services->set(ZitadelPermissions::class)->args([service(ZitadelAuth::class), $assurances]);
        $services->set(ZitadelVoter::class)->args([service(ZitadelPermissions::class)])->tag('security.voter');
        $services->set('zitadel.access_denied_handler', ZitadelAccessDeniedHandler::class)
            ->args([service(ZitadelPermissions::class), service('security.helper'), service(ZitadelRequestAdapter::class), service(ZitadelAuth::class)]);

        $resources = self::resources($config, $services, $builder);
        $services->set(ZitadelRouteController::class)
            ->args([service(ZitadelAuth::class), service(ZitadelRequestAdapter::class), self::text($config, 'callback_path')])
            ->public();
        $services->set(ZitadelResourceMetadataController::class)
            ->args([$resources, service(ZitadelRequestAdapter::class), service('zitadel.psr17')])
            ->public();
        $services->set(ZitadelCheckCommand::class)
            ->args([service_closure(ZitadelAuth::class)])
            ->tag('console.command');

        // The MCP parts need the optional package `mcp/sdk`.
        if (interface_exists(RegistryInterface::class)) {
            $mcp = is_array($config['mcp'] ?? null) ? $config['mcp'] : [];
            $services->set(ZitadelMcpEndpointFactory::class)
                ->args([service(ZitadelAuth::class), $mcp['origins'] ?? [], $mcp['visible_to_everyone'] ?? false])
                ->public();
        }
    }

    /**
     * One protected resource and one authenticator for each entry of `resources`.
     *
     * @param array<array-key, mixed> $config
     * @return list<ReferenceConfigurator>
     */
    private static function resources(array $config, \Symfony\Component\DependencyInjection\Loader\Configurator\ServicesConfigurator $services, ContainerBuilder $builder): array
    {
        $resources = [];
        foreach (is_array($config['resources'] ?? null) ? $config['resources'] : [] as $name => $settings) {
            $settings = is_array($settings) ? $settings : [];
            $id = 'zitadel.resource.' . $name;
            $proofs = is_array($settings['proofs'] ?? null) ? $settings['proofs'] : [];
            $services->set($id, ZitadelProtectedResource::class)
                ->factory(ZitadelAuthFactory::resource(...))
                ->args([
                    service(ZitadelAuth::class),
                    array_diff_key($settings, ['proofs' => true]),
                    array_values(array_map(static fn(mixed $proof): ReferenceConfigurator => service(is_string($proof) ? $proof : ''), $proofs)),
                ]);
            $services->set('zitadel.authenticator.' . $name, ZitadelBearerAuthenticator::class)
                ->args([
                    service($id),
                    service(ZitadelRequestAdapter::class),
                    service(ZitadelUserFactoryInterface::class),
                    service('security.helper'),
                    service('zitadel.psr17'),
                ]);
            $builder->registerAliasForArgument($id, ZitadelProtectedResource::class, (string) $name);
            $resources[] = service($id);
        }

        return $resources;
    }

    /** @param array<array-key, mixed> $config */
    private static function decider(array $config, \Symfony\Component\DependencyInjection\Loader\Configurator\ServicesConfigurator $services): ?ReferenceConfigurator
    {
        $own = self::optional($config, 'decider');
        $authzen = is_array($config['authzen'] ?? null) ? $config['authzen'] : [];
        if ($own !== null) {
            $services->alias(ZitadelDeciderInterface::class, $own);
        } elseif (array_key_exists('endpoint', $authzen)) {
            // The decision point needs the Zitadel object, so it is built at the first question.
            $services->set(ZitadelDeciderInterface::class)
                ->class(ZitadelDeciderInterface::class)
                ->factory(ZitadelAuthFactory::authZen(...))
                ->args([service_closure(ZitadelAuth::class), $authzen['endpoint'], $authzen['id_encoding'] ?? 'none']);
        } else {
            return null;
        }

        return service(ZitadelDeciderInterface::class);
    }

    /** @param array<array-key, mixed> $config */
    private static function reference(array $config, string $name): ?ReferenceConfigurator
    {
        $id = self::optional($config, $name);

        return $id === null ? null : service($id);
    }

    /** @param array<array-key, mixed> $config */
    private static function optional(array $config, string $name): ?string
    {
        $value = $config[$name] ?? null;

        return is_string($value) && $value !== '' ? $value : null;
    }

    /** @param array<array-key, mixed> $config */
    private static function text(array $config, string $name): string
    {
        return self::optional($config, $name) ?? '';
    }
}
