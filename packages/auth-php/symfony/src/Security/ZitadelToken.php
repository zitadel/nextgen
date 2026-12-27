<?php

declare(strict_types=1);

namespace Zitadel\Auth\Symfony\Security;

use Symfony\Component\Security\Core\Authentication\Token\TokenInterface;
use Symfony\Component\Security\Http\Authenticator\Passport\Passport;
use Symfony\Component\Security\Http\Authenticator\Token\PostAuthenticationToken;
use Zitadel\Auth\Dialect\ZitadelPrincipal;

/**
 * The security token of a caller. The principal is an attribute of it, so that it stays when the
 * application has an own user class.
 */
final class ZitadelToken
{
    public const string PRINCIPAL = 'zitadel.principal';

    /** Set on the token of the request that finished a login, and on no other. */
    public const string LOGIN = 'zitadel.login';

    /** The token of a passport whose attribute `PRINCIPAL` holds the caller. */
    public static function fromPassport(Passport $passport, string $firewallName): TokenInterface
    {
        $principal = $passport->getAttribute(self::PRINCIPAL);
        if (!$principal instanceof ZitadelPrincipal) {
            throw new \LogicException('The passport holds no principal.');
        }
        $user = $passport->getUser();
        $token = new PostAuthenticationToken($user, $firewallName, array_values($user->getRoles()));
        $token->setAttribute(self::PRINCIPAL, $principal);

        return $token;
    }

    public static function principal(?TokenInterface $token): ?ZitadelPrincipal
    {
        if ($token === null || !$token->hasAttribute(self::PRINCIPAL)) {
            return null;
        }
        $principal = $token->getAttribute(self::PRINCIPAL);

        return $principal instanceof ZitadelPrincipal ? $principal : null;
    }
}
