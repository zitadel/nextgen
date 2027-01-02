<?php

declare(strict_types=1);

namespace Zitadel\Auth\Symfony\Tests;

use PHPUnit\Framework\TestCase;
use Symfony\Component\HttpFoundation\Request;
use Symfony\Component\HttpKernel\ControllerMetadata\ArgumentMetadata;
use Symfony\Component\Security\Core\Authentication\Token\Storage\TokenStorage;
use Symfony\Component\Security\Core\Authentication\Token\TokenInterface;
use Symfony\Component\Security\Core\User\InMemoryUser;
use Symfony\Component\Security\Http\Authenticator\Token\PostAuthenticationToken;
use Zitadel\Auth\Dialect\ZitadelPrincipal;
use Zitadel\Auth\Symfony\Security\ZitadelToken;
use Zitadel\Auth\Symfony\ZitadelPrincipalResolver;

final class ZitadelPrincipalResolverTest extends TestCase
{
    public function testGivesThePrincipalOfTheSecurityToken(): void
    {
        $principal = Fixtures::principal();
        $token = new PostAuthenticationToken(new InMemoryUser('ada', null), 'main', []);
        $token->setAttribute(ZitadelToken::PRINCIPAL, $principal);

        self::assertSame([$principal], $this->resolve(new Request(), ZitadelPrincipal::class, false, $token));
    }

    public function testGivesNoPrincipalOfACookieThatTheFirewallDidNotAccept(): void
    {
        $request = new Request(attributes: [ZitadelPrincipal::class => Fixtures::principal()]);

        self::assertSame([null], $this->resolve($request, ZitadelPrincipal::class, true));
        self::assertSame([], $this->resolve($request, ZitadelPrincipal::class, false));
    }

    public function testGivesNullOnlyToANullableArgument(): void
    {
        self::assertSame([null], $this->resolve(new Request(), ZitadelPrincipal::class, true));
        self::assertSame([], $this->resolve(new Request(), ZitadelPrincipal::class, false));
        self::assertSame([], $this->resolve(new Request(), 'string', true));
    }

    /** @return list<mixed> */
    private function resolve(Request $request, string $type, bool $nullable, ?TokenInterface $token = null): array
    {
        $tokens = new TokenStorage();
        $tokens->setToken($token);
        $argument = new ArgumentMetadata('a', $type, false, false, null, $nullable);

        return array_values([...new ZitadelPrincipalResolver($tokens)->resolve($request, $argument)]);
    }
}
