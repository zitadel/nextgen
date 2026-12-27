<?php

declare(strict_types=1);

namespace Zitadel\Auth\Symfony\Security;

use Nyholm\Psr7\ServerRequest;
use Symfony\Component\HttpFoundation\Request;
use Zitadel\Auth\Authorize\ZitadelAssurance;
use Zitadel\Auth\Dialect\ZitadelPrincipal;
use Zitadel\Auth\Failure\ZitadelAuthException;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Failure\ZitadelErrorCode;
use Zitadel\Auth\Guard\ZitadelGuardInterface;
use Zitadel\Auth\Guard\ZitadelRefuse;
use Zitadel\Auth\Identifier\ZitadelRole;
use Zitadel\Auth\Identifier\ZitadelScope;
use Zitadel\Auth\Identifier\ZitadelTeamId;
use Zitadel\Auth\Permission\ZitadelAction;
use Zitadel\Auth\Permission\ZitadelObjectRef;
use Zitadel\Auth\ZitadelAuth;

/**
 * Judges a permission that Symfony asks for, with the guards of the library:
 *
 * - `zitadel.role:<role>`, with a team ID as the subject for one team
 * - `zitadel.scope:<scope>`
 * - `zitadel.action:<action>`, with a `ZitadelObjectRef` as the subject
 * - `zitadel.mfa`, `zitadel.step_up:<name of zitadel.assurances>`, or `zitadel.step_up` with a
 *   `ZitadelAssurance` as the subject
 * - `zitadel.no_actor`
 */
final readonly class ZitadelPermissions
{
    public const string PREFIX = 'zitadel.';

    /** @param array<array-key, mixed> $assurances `zitadel.assurances` */
    public function __construct(private ZitadelAuth $auth, private array $assurances = []) {}

    /** Null when the caller has the permission, else why not. */
    public function refusal(ZitadelPrincipal $principal, string $attribute, mixed $subject = null): ?ZitadelRefuse
    {
        // `access_control` asks with the request as the subject.
        $subject = $subject instanceof Request ? null : $subject;
        [$kind, $name] = explode(':', substr($attribute, strlen(self::PREFIX)), 2) + [1 => ''];
        $denied = new ZitadelRefuse(403, ZitadelErrorCode::PermissionMissing);
        $guards = $this->auth->guards;

        if ($kind === 'action') {
            if ($subject !== null && !$subject instanceof ZitadelObjectRef) {
                return $denied;
            }
            try {
                return $this->auth->can($principal, new ZitadelAction($name), object: $subject)->allowed ? null : $denied;
            } catch (ZitadelConfigInvalidException $e) {
                throw $e;
            } catch (ZitadelAuthException $e) {
                return new ZitadelRefuse(503, $e->errorCode, headers: ['Retry-After' => '5'], previous: $e);
            }
        }
        if ($kind === 'role') {
            // A subject that names no team must not widen the question to every team.
            if ($subject !== null && !is_string($subject) && !$subject instanceof ZitadelTeamId) {
                return $denied;
            }

            return $this->decide($guards->role(new ZitadelRole($name), is_string($subject) ? new ZitadelTeamId($subject) : $subject), $principal);
        }

        return $this->decide(match ($kind) {
            'scope' => $guards->scope(new ZitadelScope($name)),
            'mfa' => $guards->stepUp(new ZitadelAssurance(mfa: true)),
            'no_actor' => $guards->noActor(),
            'step_up' => $guards->stepUp($subject instanceof ZitadelAssurance ? $subject : $this->assurance($name)),
            default => throw new ZitadelConfigInvalidException($attribute, 'is not a permission of Zitadel'),
        }, $principal);
    }

    private function decide(ZitadelGuardInterface $guard, ZitadelPrincipal $principal): ?ZitadelRefuse
    {
        $result = $guard->decide(new ServerRequest('GET', '/')->withAttribute(ZitadelPrincipal::class, $principal));

        return match (true) {
            $result instanceof ZitadelRefuse => $result,
            $result instanceof \Zitadel\Auth\Guard\ZitadelProceed => null,
            default => new ZitadelRefuse(403, ZitadelErrorCode::PermissionMissing),
        };
    }

    private function assurance(string $name): ZitadelAssurance
    {
        $settings = $this->assurances[$name] ?? null;
        if (!is_array($settings)) {
            throw new ZitadelConfigInvalidException('zitadel.assurances.' . $name, 'is not configured');
        }
        $maxAge = $settings['max_age'] ?? null;
        $acr = $settings['acr'] ?? [];

        return new ZitadelAssurance(
            mfa: ($settings['mfa'] ?? false) === true,
            maxAge: is_int($maxAge) ? new \DateInterval('PT' . $maxAge . 'S') : null,
            acr: is_array($acr) ? array_values(array_filter($acr, is_string(...))) : [],
        );
    }
}
