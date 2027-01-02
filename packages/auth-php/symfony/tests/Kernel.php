<?php

declare(strict_types=1);

namespace Zitadel\Auth\Symfony\Tests;

use Psr\Log\NullLogger;
use Symfony\Bundle\FrameworkBundle\FrameworkBundle;
use Symfony\Bundle\FrameworkBundle\Kernel\MicroKernelTrait;
use Symfony\Bundle\SecurityBundle\SecurityBundle;
use Symfony\Component\DependencyInjection\Loader\Configurator\ContainerConfigurator;
use Symfony\Component\HttpFoundation\Response;
use Symfony\Component\HttpKernel\Kernel as SymfonyKernel;
use Symfony\Component\Routing\Loader\Configurator\RoutingConfigurator;
use Symfony\Component\Security\Core\Authorization\AuthorizationCheckerInterface;
use Symfony\Component\Security\Csrf\CsrfTokenManagerInterface;
use Symfony\Component\Security\Http\Attribute\CurrentUser;
use Symfony\Component\Security\Http\Attribute\IsGranted;
use Zitadel\Auth\Dialect\ZitadelPrincipal;
use Zitadel\Auth\Permission\ZitadelObjectRef;
use Zitadel\Auth\Symfony\Security\ZitadelUser;
use Zitadel\Auth\Symfony\ZitadelBundle;

/**
 * A small application with the bundle, a stateless web firewall and, when the configuration has
 * `resources.orders`, a firewall of an API.
 */
final class Kernel extends SymfonyKernel
{
    use MicroKernelTrait;

    public const string SECRET = '0123456789abcdef0123456789abcdef';

    /**
     * @param array<string, mixed> $zitadel replaces values of the `zitadel` configuration
     * @param array<string, string> $services further services, class by ID, with autowiring
     */
    public function __construct(
        private readonly array $zitadel = [],
        private readonly array $services = [],
        private readonly bool $stateless = true,
        private readonly string $issuer = 'https://issuer.example.com',
    ) {
        parent::__construct('test', false);
    }

    /** @return iterable<\Symfony\Component\HttpKernel\Bundle\BundleInterface> */
    public function registerBundles(): iterable
    {
        yield new FrameworkBundle();
        yield new SecurityBundle();
        yield new ZitadelBundle();
    }

    #[\Override]
    public function getProjectDir(): string
    {
        return dirname(__DIR__) . '/build/app';
    }

    #[\Override]
    public function getCacheDir(): string
    {
        // Without debug Symfony keeps a compiled container, also when the code or the Symfony
        // version changed. So each test process compiles its own.
        return $this->getProjectDir() . '/cache/' . getmypid() . '-'
            . hash('xxh128', serialize([$this->zitadel, $this->services, $this->stateless, $this->issuer]));
    }

    #[\Override]
    public function getLogDir(): string
    {
        return $this->getProjectDir() . '/log';
    }

    protected function configureContainer(ContainerConfigurator $container): void
    {
        $container->extension('framework', [
            'secret' => 'test',
            'test' => true,
            'csrf_protection' => ['stateless_token_ids' => ['logout']],
            'cache' => ['app' => 'cache.adapter.filesystem'],
            'lock' => 'flock',
        ]);
        $container->extension('zitadel', array_replace([
            'issuer' => $this->issuer,
            'client_id' => 'test-client',
            'client_secret' => 'test-client-secret',
            'redirect_url' => 'http://localhost/auth/callback',
            'secret' => self::SECRET,
            'session_idle' => 3600,
            'session_max' => 7200,
            'assurances' => ['strong' => ['mfa' => true]],
        ], $this->zitadel));

        $firewalls = [];
        if (isset($this->zitadel['resources'])) {
            $firewalls['api'] = [
                'pattern' => '^/api/',
                'stateless' => true,
                'custom_authenticators' => ['zitadel.authenticator.orders'],
                'entry_point' => 'zitadel.authenticator.orders',
                'access_denied_handler' => 'zitadel.access_denied_handler',
            ];
        }
        $firewalls['main'] = [
            'stateless' => $this->stateless,
            'custom_authenticators' => ['zitadel.authenticator.session'],
            'entry_point' => 'zitadel.authenticator.session',
            'access_denied_handler' => 'zitadel.access_denied_handler',
            'logout' => ['path' => '/auth/logout', 'enable_csrf' => true],
        ];
        $container->extension('security', [
            'firewalls' => $firewalls,
            'access_control' => [
                ['path' => '^/(auth|__nextgen)/', 'roles' => 'PUBLIC_ACCESS'],
                ['path' => '^/(open|csrf|mcp|webhook|api/public|\.well-known/)', 'roles' => 'PUBLIC_ACCESS'],
                ['path' => '^/owner-area', 'roles' => 'zitadel.role:owner'],
                ['path' => '^/', 'roles' => 'IS_AUTHENTICATED_FULLY'],
            ],
        ]);
        $services = $container->services();
        $services->set('logger', NullLogger::class);
        foreach ($this->services as $id => $class) {
            $services->set($id, $class)->autowire()->autoconfigure()->public();
        }
    }

    protected function configureRoutes(RoutingConfigurator $routes): void
    {
        // Before the import of the metadata, which would else take the path of the MCP server.
        if (isset($this->services['spec.mcp'])) {
            $routes->add('mcp', '/mcp')->controller('spec.mcp::handle');
            $routes->add('mcp_metadata', '/.well-known/oauth-protected-resource/mcp')->controller('spec.mcp::metadata');
        }
        if (isset($this->services['spec.webhook'])) {
            $routes->add('webhook', '/webhook')->controller('spec.webhook::handle');
        }
        $routes->import(dirname(__DIR__) . '/config/routes.php');
        $routes->import(dirname(__DIR__) . '/config/metadata.php');
        foreach ([
            '/open' => 'open',
            '/csrf' => 'csrf',
            '/who' => 'who',
            '/admin' => 'admin',
            '/team/{team}' => 'team',
            '/owner-area' => 'who',
            '/scoped' => 'scoped',
            '/mfa' => 'mfa',
            '/strong' => 'strong',
            '/action' => 'action',
            '/api/orders' => 'who',
            '/api/public' => 'open',
            '/api/refunds' => 'scoped',
        ] as $path => $method) {
            $routes->add('app' . str_replace(['/', '{', '}'], '_', $path), $path)->controller('kernel::' . $method);
        }
    }

    public function open(?ZitadelPrincipal $principal = null): Response
    {
        return new Response($principal->id->value ?? 'guest');
    }

    public function csrf(): Response
    {
        $tokens = $this->service('security.csrf.token_manager');

        return new Response($tokens instanceof CsrfTokenManagerInterface ? $tokens->getToken('logout')->getValue() : '');
    }

    public function who(ZitadelPrincipal $principal, #[CurrentUser] ZitadelUser $user): Response
    {
        return new Response($principal->id->value . ' ' . implode(',', $user->getRoles()));
    }

    #[IsGranted('zitadel.role:admin')]
    public function admin(): Response
    {
        return new Response('admin');
    }

    #[IsGranted('zitadel.role:admin', subject: 'team')]
    public function team(string $team): Response
    {
        return new Response($team);
    }

    #[IsGranted('zitadel.scope:orders:refund')]
    public function scoped(): Response
    {
        return new Response('scoped');
    }

    public function action(): Response
    {
        $checker = $this->service('security.authorization_checker');
        $object = new ZitadelObjectRef('order', '1');
        $granted = $checker instanceof AuthorizationCheckerInterface && $checker->isGranted('zitadel.action:orders.refund', $object);

        return new Response($granted ? 'refunded' : 'denied', $granted ? 200 : 403);
    }

    #[IsGranted('zitadel.mfa')]
    public function mfa(): Response
    {
        return new Response('mfa');
    }

    #[IsGranted('zitadel.step_up:strong')]
    public function strong(): Response
    {
        return new Response('strong');
    }

    private function service(string $id): mixed
    {
        $container = $this->getContainer()->get('test.service_container');

        return $container instanceof \Psr\Container\ContainerInterface ? $container->get($id) : null;
    }
}
