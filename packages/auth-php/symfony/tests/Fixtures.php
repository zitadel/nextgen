<?php

declare(strict_types=1);

namespace Zitadel\Auth\Symfony\Tests;

use Nyholm\Psr7\Factory\Psr17Factory;
use Nyholm\Psr7\Response;
use Zitadel\Auth\Dialect\ZitadelPrincipal;
use Zitadel\Auth\Dialect\ZitadelPrincipalKind;
use Zitadel\Auth\Identifier\ZitadelScope;
use Zitadel\Auth\Identifier\ZitadelTeamId;
use Zitadel\Auth\Identifier\ZitadelUserId;
use Zitadel\Auth\Jose\ZitadelClaims;
use Zitadel\Auth\Port\ZitadelFileLocker;
use Zitadel\Auth\Port\ZitadelMemoryCache;
use Zitadel\Auth\Symfony\ZitadelAuthFactory;
use Zitadel\Auth\Testkit\ZitadelFakeIssuer;
use Zitadel\Auth\Testkit\ZitadelScriptedTransport;
use Zitadel\Auth\ZitadelAuth;

/** Objects that many tests need, without a network call. */
final class Fixtures
{
    public const array SETTINGS = [
        'issuer' => 'https://issuer.example.com',
        'client_id' => 'app',
        'redirect_url' => 'http://localhost/auth/callback',
        'secret' => Kernel::SECRET,
        'session_idle' => 3600,
        'session_max' => 7200,
    ];

    public static function issuer(): ZitadelFakeIssuer
    {
        $factory = new Psr17Factory();

        return new ZitadelFakeIssuer($factory, $factory);
    }

    /** @param array<string, mixed> $settings replaces values of SETTINGS */
    public static function auth(array $settings = [], ?ZitadelFakeIssuer $issuer = null): ZitadelAuth
    {
        return ZitadelAuthFactory::create(
            array_replace(self::SETTINGS, $settings),
            '/auth/callback',
            $issuer ?? self::issuer(),
            new Psr17Factory(),
            new ZitadelMemoryCache(),
            new ZitadelFileLocker(),
        );
    }

    /**
     * @param array<string, list<string>> $roles team IDs by role
     * @param list<string> $scopes
     * @param list<string> $amr
     */
    public static function principal(
        array $roles = [],
        array $scopes = [],
        ZitadelPrincipalKind $kind = ZitadelPrincipalKind::User,
        array $amr = ['pwd'],
        ?string $actor = null,
        ?string $team = 'acme',
    ): ZitadelPrincipal {
        return new ZitadelPrincipal(
            $kind,
            new ZitadelUserId('ada'),
            new ZitadelClaims([]),
            team: $team === null ? null : new ZitadelTeamId($team),
            roles: $roles,
            scopes: array_map(static fn(string $s): ZitadelScope => new ZitadelScope($s), $scopes),
            amr: $amr,
            actor: $actor === null ? null : new ZitadelUserId($actor),
        );
    }

    /** A booted application, with the handlers of PHPUnit restored. */
    public static function kernel(Kernel $kernel): Kernel
    {
        $kernel->boot();
        restore_exception_handler();

        return $kernel;
    }

    /** A service of the application, also a private one. */
    public static function service(Kernel $kernel, string $id): ?object
    {
        $container = $kernel->getContainer()->get('test.service_container');

        return $container instanceof \Psr\Container\ContainerInterface ? self::object($container->get($id)) : null;
    }

    private static function object(mixed $value): ?object
    {
        return is_object($value) ? $value : null;
    }

    /** The application of the hosted mode, against a server that answers every call the same way. */
    public static function hosted(ZitadelScriptedTransport $server): ZitadelAuth
    {
        return ZitadelAuthFactory::create(
            [
                'url' => 'https://id.example.com',
                'project_id' => 'abc',
                'project_secret' => 'secret',
            ],
            '/auth/callback',
            $server,
            new Psr17Factory(),
            new ZitadelMemoryCache(),
            new ZitadelFileLocker(),
        );
    }

    /** A server whose answer to the question about a session is a live one, or the given status. */
    public static function sessionServer(int $status = 200): ZitadelScriptedTransport
    {
        return new ZitadelScriptedTransport(static fn(): Response => new Response($status, [], (string) json_encode(
            ['session_id' => 's', 'project_id' => 'abc', 'user_id' => 'ada', 'csrf_token' => 'c'],
        )));
    }
}
