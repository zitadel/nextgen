<?php

declare(strict_types=1);

namespace Zitadel\Auth\Symfony\Security;

use Nyholm\Psr7\Factory\Psr17Factory;
use Symfony\Bundle\SecurityBundle\Security;
use Symfony\Component\HttpFoundation\Request;
use Symfony\Component\HttpFoundation\Response;
use Symfony\Component\Security\Core\Authentication\Token\TokenInterface;
use Symfony\Component\Security\Core\Exception\AuthenticationException;
use Symfony\Component\Security\Core\Exception\CustomUserMessageAuthenticationException;
use Symfony\Component\Security\Core\User\UserInterface;
use Symfony\Component\Security\Http\Authenticator\AuthenticatorInterface;
use Symfony\Component\Security\Http\Authenticator\Passport\Badge\UserBadge;
use Symfony\Component\Security\Http\Authenticator\Passport\Passport;
use Symfony\Component\Security\Http\Authenticator\Passport\SelfValidatingPassport;
use Symfony\Component\Security\Http\EntryPoint\AuthenticationEntryPointInterface;
use Zitadel\Auth\Dialect\ZitadelPrincipal;
use Zitadel\Auth\Guard\ZitadelRefuse;
use Zitadel\Auth\Resource\ZitadelProtectedResource;
use Zitadel\Auth\Symfony\ZitadelRequestAdapter;

/**
 * The access tokens of one API of `zitadel.resources`. The library checks the token and answers
 * every refusal, with its `WWW-Authenticate` challenge (RFC 6750 and RFC 9728).
 *
 * The `access_token` authenticator of Symfony is not used: it sees the token only, so it could
 * not check proofs, the kind of caller, scopes and roles.
 */
final readonly class ZitadelBearerAuthenticator implements AuthenticatorInterface, AuthenticationEntryPointInterface
{
    private const string REFUSAL = '_zitadel_refusal';

    /** @internal */
    public function __construct(
        private ZitadelProtectedResource $resource,
        private ZitadelRequestAdapter $adapter,
        private ZitadelUserFactoryInterface $users,
        private Security $security,
        private Psr17Factory $factory,
    ) {}

    #[\Override]
    public function supports(Request $request): bool
    {
        if ($this->security->getFirewallConfig($request)?->isStateless() === false) {
            throw new \LogicException('Set `stateless: true` on the firewall of the Zitadel authenticators.');
        }

        return $request->headers->has('Authorization') || $request->query->has('access_token');
    }

    #[\Override]
    public function authenticate(Request $request): Passport
    {
        $result = $this->resource->decide($this->adapter->toPsrWithBody($request));
        if ($result instanceof ZitadelRefuse) {
            $request->attributes->set(self::REFUSAL, $result);

            throw new CustomUserMessageAuthenticationException('The access token was refused.');
        }
        $principal = $result->principal ?? throw new CustomUserMessageAuthenticationException('The access token names no caller.');
        $request->attributes->set(ZitadelPrincipal::class, $principal);
        // Such as the next `DPoP-Nonce`; `ZitadelSessionListener` writes them on the response.
        $request->attributes->set(ZitadelRequestAdapter::PROOF_HEADERS, $result->headers);
        $users = $this->users;
        $id = $principal->id->value;
        $passport = new SelfValidatingPassport(new UserBadge(
            $id === '' ? throw new CustomUserMessageAuthenticationException('The access token names no caller.') : $id,
            static fn(): UserInterface => $users->create($principal),
        ));
        $passport->setAttribute(ZitadelToken::PRINCIPAL, $principal);

        return $passport;
    }

    #[\Override]
    public function createToken(Passport $passport, string $firewallName): TokenInterface
    {
        return ZitadelToken::fromPassport($passport, $firewallName);
    }

    #[\Override]
    public function onAuthenticationSuccess(Request $request, TokenInterface $token, string $firewallName): ?Response
    {
        return null;
    }

    #[\Override]
    public function onAuthenticationFailure(Request $request, AuthenticationException $exception): Response
    {
        $refusal = $request->attributes->get(self::REFUSAL);

        // Without a refusal of the library, the application refused the user.
        return $refusal instanceof ZitadelRefuse ? $this->response($refusal) : new Response('', 403);
    }

    #[\Override]
    public function start(Request $request, ?AuthenticationException $authException = null): Response
    {
        $result = $this->resource->decide($this->adapter->toPsr($request));

        return $result instanceof ZitadelRefuse ? $this->response($result) : new Response('', 403);
    }

    private function response(ZitadelRefuse $refusal): Response
    {
        return $this->adapter->toSymfony($refusal->toResponse($this->factory, $this->factory));
    }
}
