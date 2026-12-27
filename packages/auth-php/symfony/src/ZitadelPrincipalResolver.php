<?php

declare(strict_types=1);

namespace Zitadel\Auth\Symfony;

use Symfony\Component\HttpFoundation\Request;
use Symfony\Component\HttpKernel\Controller\ValueResolverInterface;
use Symfony\Component\HttpKernel\ControllerMetadata\ArgumentMetadata;
use Symfony\Component\Security\Core\Authentication\Token\Storage\TokenStorageInterface;
use Zitadel\Auth\Dialect\ZitadelPrincipal;
use Zitadel\Auth\Session\ZitadelUserSession;
use Zitadel\Auth\Symfony\Security\ZitadelToken;

/**
 * Gives a controller argument of the type `ZitadelPrincipal` the caller that the firewall
 * accepted, and one of the type `ZitadelUserSession` the session of that caller. A nullable
 * argument gets null when there is none.
 *
 * @internal
 */
final readonly class ZitadelPrincipalResolver implements ValueResolverInterface
{
    public function __construct(private TokenStorageInterface $tokens) {}

    /** @return iterable<mixed> */
    #[\Override]
    public function resolve(Request $request, ArgumentMetadata $argument): iterable
    {
        $type = $argument->getType();
        if ($type !== ZitadelPrincipal::class && $type !== ZitadelUserSession::class) {
            return [];
        }
        // Not the principal of the cookie: the firewall can have refused it, or not run at all.
        $value = ZitadelToken::principal($this->tokens->getToken());
        if ($type === ZitadelUserSession::class) {
            $session = $request->attributes->get($type);
            $value = $session instanceof ZitadelUserSession && $session->userId->value === $value?->id->value ? $session : null;
        }
        if ($value === null && !$argument->isNullable()) {
            return [];
        }

        return [$value];
    }
}
