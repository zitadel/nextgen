<?php

declare(strict_types=1);

namespace Zitadel\Auth\Laravel\Http\Middleware;

use Illuminate\Contracts\Auth\Factory;
use Illuminate\Contracts\Foundation\Application;
use Illuminate\Http\Request;
use Symfony\Component\HttpFoundation\Response;
use Zitadel\Auth\Authorize\ZitadelAssurance;
use Zitadel\Auth\Dialect\ZitadelPrincipal;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Guard\ZitadelActorGuard;
use Zitadel\Auth\Guard\ZitadelAllGuards;
use Zitadel\Auth\Guard\ZitadelAssuranceGuard;
use Zitadel\Auth\Guard\ZitadelGuardInterface;
use Zitadel\Auth\Guard\ZitadelGuardMiddleware;
use Zitadel\Auth\Guard\ZitadelPermissionGuard;
use Zitadel\Auth\Identifier\ZitadelRole;
use Zitadel\Auth\Identifier\ZitadelScope;
use Zitadel\Auth\Identifier\ZitadelTeamId;
use Zitadel\Auth\Laravel\ZitadelRequestAdapter;
use Zitadel\Auth\Permission\ZitadelAction;
use Zitadel\Auth\Permission\ZitadelRoleDecider;
use Zitadel\Auth\Permission\ZitadelScopeDecider;
use Zitadel\Auth\ZitadelAuth;

/**
 * Applies one guard of the library to a route:
 * `->middleware(ZitadelRequire::role('admin', team: 'acme'))`.
 *
 * `role`, `scope`, `can`, `stepUp` and `noActor` judge the caller that the session or an earlier
 * guard found, and answer 401 without one.
 */
final readonly class ZitadelRequire
{
    public function __construct(private Application $app, private ZitadelRequestAdapter $adapter) {}

    public static function login(): string
    {
        return self::named(['login']);
    }

    public static function role(string $role, ?string $team = null): string
    {
        return self::named(['role', new ZitadelRole($role)->value, $team]);
    }

    public static function scope(string $scope): string
    {
        return self::named(['scope', new ZitadelScope($scope)->value]);
    }

    public static function can(string $action): string
    {
        return self::named(['can', new ZitadelAction($action)->name]);
    }

    public static function stepUp(ZitadelAssurance $assurance): string
    {
        return self::named(['stepUp', $assurance->mfa, $assurance->maxAgeSeconds, $assurance->acr]);
    }

    public static function noActor(): string
    {
        return self::named(['noActor']);
    }

    /** For an API: a request with a session passes, and no login starts. */
    public static function reject(): string
    {
        return self::named(['reject']);
    }

    /**
     * An own guard, or a protected API of the library, by its name in the container.
     *
     * @param string $abstract a class name or a binding of a `ZitadelGuardInterface`
     */
    public static function guard(string $abstract): string
    {
        return self::named(['guard', $abstract]);
    }

    /** @param \Closure(Request): Response $next */
    public function handle(Request $request, \Closure $next, string $guard): Response
    {
        $auth = $this->app->make(ZitadelAuth::class);
        $middleware = new ZitadelGuardMiddleware($this->build($auth, $guard), $auth->services->http);

        return $this->adapter->through($middleware, $request, function (Request $request) use ($next): Response {
            // As with `auth:zitadel`, `Auth::user()` and gates now mean the caller that passed.
            if ($request->attributes->get(ZitadelPrincipal::class) instanceof ZitadelPrincipal) {
                $this->app->make(Factory::class)->shouldUse('zitadel');
            }

            return $next($request);
        });
    }

    /** @param list<mixed> $parts encoded, because Laravel splits the parameters at commas */
    private static function named(array $parts): string
    {
        $json = json_encode($parts, JSON_THROW_ON_ERROR);

        return self::class . ':' . rtrim(strtr(base64_encode($json), '+/', '-_'), '=');
    }

    private function build(ZitadelAuth $auth, string $encoded): ZitadelGuardInterface
    {
        $parts = json_decode((string) base64_decode(strtr($encoded, '-_', '+/'), true), true);
        $parts = is_array($parts) ? array_values($parts) : [];
        $kind = $parts[0] ?? null;
        $text = $parts[1] ?? null;
        $team = $parts[2] ?? null;

        return match (true) {
            $kind === 'login' => $auth->guards->login(),
            $kind === 'reject' => $auth->guards->reject(),
            $kind === 'noActor' => new ZitadelActorGuard(),
            $kind === 'role' && is_string($text) => new ZitadelPermissionGuard(
                new ZitadelRoleDecider(),
                new ZitadelRole($text),
                is_string($team) ? new ZitadelTeamId($team) : null,
            ),
            $kind === 'scope' && is_string($text) => new ZitadelPermissionGuard(new ZitadelScopeDecider(), new ZitadelScope($text)),
            // Without a decider nothing is allowed, and a set of no guards refuses every request.
            $kind === 'can' && is_string($text) => $auth->options->decider === null
                ? new ZitadelAllGuards()
                : new ZitadelPermissionGuard($auth->options->decider, new ZitadelAction($text)),
            $kind === 'stepUp' => $this->assuranceGuard($auth, $parts),
            $kind === 'guard' && is_string($text) => $this->own($text),
            default => throw new ZitadelConfigInvalidException('middleware', 'build it with a method of ZitadelRequire'),
        };
    }

    /** @param list<mixed> $parts */
    private function assuranceGuard(ZitadelAuth $auth, array $parts): ZitadelAssuranceGuard
    {
        [$mfa, $maxAge, $acr] = [$parts[1] ?? null, $parts[2] ?? null, $parts[3] ?? null];
        $assurance = new ZitadelAssurance(
            mfa: $mfa === true,
            maxAge: is_int($maxAge) ? new \DateInterval('PT' . $maxAge . 'S') : null,
            acr: is_array($acr) ? array_values(array_filter($acr, is_string(...))) : [],
        );

        return new ZitadelAssuranceGuard($assurance, $auth->options->clock, $auth->options->mfaAcrValues, $auth->config->leewaySeconds());
    }

    private function own(string $abstract): ZitadelGuardInterface
    {
        $guard = $this->app->make($abstract);

        return $guard instanceof ZitadelGuardInterface
            ? $guard
            : throw new ZitadelConfigInvalidException($abstract, 'is not a ZitadelGuardInterface');
    }
}
