<?php

declare(strict_types=1);

namespace Zitadel\Auth\Symfony\Security;

use Psr\Http\Message\ResponseFactoryInterface;
use Psr\Http\Message\ResponseInterface;
use Psr\Http\Message\ServerRequestInterface;
use Psr\Http\Server\RequestHandlerInterface;
use Symfony\Bundle\SecurityBundle\Security;
use Symfony\Component\HttpFoundation\Request;
use Symfony\Component\HttpFoundation\Response;
use Symfony\Component\Security\Core\Authentication\Token\TokenInterface;
use Symfony\Component\Security\Core\Exception\AuthenticationException;
use Symfony\Component\Security\Core\Exception\CustomUserMessageAuthenticationException;
use Symfony\Component\Security\Http\Authenticator\AuthenticatorInterface;
use Symfony\Component\Security\Http\Authenticator\Passport\Badge\UserBadge;
use Symfony\Component\Security\Http\Authenticator\Passport\Passport;
use Symfony\Component\Security\Http\Authenticator\Passport\SelfValidatingPassport;
use Symfony\Component\Security\Http\EntryPoint\AuthenticationEntryPointInterface;
use Zitadel\Auth\Dialect\ZitadelPrincipal;
use Zitadel\Auth\Failure\ZitadelAuthException;
use Zitadel\Auth\Failure\ZitadelProblem;
use Zitadel\Auth\Failure\ZitadelTemporaryException;
use Zitadel\Auth\Guard\ZitadelGuardMiddleware;
use Zitadel\Auth\Internal\CrossSite;
use Zitadel\Auth\Login\ZitadelLoginResult;
use Zitadel\Auth\Middleware\ZitadelRouteHandler;
use Zitadel\Auth\Session\ZitadelUserSession;
use Zitadel\Auth\Symfony\ZitadelRequestAdapter;
use Zitadel\Auth\ZitadelAuth;

/**
 * The login of a browser with ZITADEL (authorization code with PKCE).
 *
 * It finishes the login at the callback, and it authenticates every later request from the
 * session that `ZitadelSessionListener` loaded. As the entry point it sends a browser to the
 * login and answers 401 to everything else. The firewall must be stateless: the session is in
 * the cookies of the library, and a copy in the PHP session would survive a logout.
 */
final readonly class ZitadelSessionAuthenticator implements AuthenticatorInterface, AuthenticationEntryPointInterface
{
    private const string RESULT = '_zitadel_login_result';

    public function __construct(
        private ZitadelAuth $auth,
        private ZitadelRequestAdapter $adapter,
        private ZitadelUserFactoryInterface $users,
        private Security $security,
        private string $callbackPath = '/auth/callback',
    ) {}

    #[\Override]
    public function supports(Request $request): bool
    {
        if ($this->security->getFirewallConfig($request)?->isStateless() === false) {
            throw new \LogicException('Set `stateless: true` on the firewall of the Zitadel authenticators.');
        }

        // A session does not authenticate a write from another origin. A route that needs a login
        // then asks the entry point, whose guard answers 403.
        return $this->isCallback($request) || (
            $request->attributes->get(ZitadelPrincipal::class) instanceof ZitadelPrincipal
            && !CrossSite::writes($this->adapter->toPsr($request))
        );
    }

    #[\Override]
    public function authenticate(Request $request): Passport
    {
        if ($this->isCallback($request)) {
            try {
                $result = $this->auth->login->finish($this->adapter->toPsr($request));
                $principal = $result->session->principal($this->auth->options->dialect);
            } catch (ZitadelAuthException $e) {
                throw new AuthenticationException('The login failed.', previous: $e);
            }
            $request->attributes->set(self::RESULT, $result);
            $request->attributes->set(ZitadelUserSession::class, $result->session);
            $request->attributes->set(ZitadelPrincipal::class, $principal);
        }
        $principal = $request->attributes->get(ZitadelPrincipal::class);
        if (!$principal instanceof ZitadelPrincipal) {
            throw new CustomUserMessageAuthenticationException('There is no login.');
        }
        $users = $this->users;
        $id = $principal->id->value;

        $passport = new SelfValidatingPassport(new UserBadge(
            $id === '' ? throw new CustomUserMessageAuthenticationException('There is no login.') : $id,
            static fn(): \Symfony\Component\Security\Core\User\UserInterface => $users->create($principal),
        ));
        $passport->setAttribute(ZitadelToken::PRINCIPAL, $principal);
        $passport->setAttribute(ZitadelToken::LOGIN, $this->isCallback($request));

        return $passport;
    }

    #[\Override]
    public function createToken(Passport $passport, string $firewallName): TokenInterface
    {
        $token = ZitadelToken::fromPassport($passport, $firewallName);
        if ($passport->getAttribute(ZitadelToken::LOGIN) === true) {
            $token->setAttribute(ZitadelToken::LOGIN, true);
        }

        return $token;
    }

    #[\Override]
    public function onAuthenticationSuccess(Request $request, TokenInterface $token, string $firewallName): ?Response
    {
        $result = $request->attributes->get(self::RESULT);
        if (!$result instanceof ZitadelLoginResult) {
            return null;
        }
        $response = new Response('', 303, ['Location' => $result->returnTo->toString(), 'Cache-Control' => 'no-store']);
        $this->adapter->addCookies($result->cookies, $response);

        return $response;
    }

    #[\Override]
    public function onAuthenticationFailure(Request $request, AuthenticationException $exception): ?Response
    {
        if (!$this->isCallback($request)) {
            // A user that the application refused goes on without a login.
            return null;
        }
        $cause = $exception->getPrevious();
        $status = $cause instanceof ZitadelAuthException ? $cause->errorCode->httpStatus() : 403;
        $problem = new ZitadelProblem(
            null,
            'Authentication failed',
            $status,
            extensions: $cause instanceof ZitadelAuthException ? ['code' => $cause->errorCode->value] : [],
        );
        $http = $this->auth->services->http;
        $response = $this->adapter->toSymfony($problem->toResponse($http->responseFactory, $http->streamFactory));
        $response->headers->set('Cache-Control', 'no-store');
        if ($cause instanceof ZitadelTemporaryException) {
            $response->headers->set('Retry-After', '5');
        }

        return $response;
    }

    #[\Override]
    public function start(Request $request, ?AuthenticationException $authException = null): Response
    {
        // A redirect from the login itself would never end.
        if (str_starts_with($request->getPathInfo(), ZitadelRouteHandler::base($this->callbackPath))) {
            return new Response('', 401);
        }
        // The middleware writes the answer of the guard, with its cookies.
        $http = $this->auth->services->http;
        $refused = new class ($http->responseFactory) implements RequestHandlerInterface {
            public function __construct(private readonly ResponseFactoryInterface $responses) {}

            #[\Override]
            public function handle(ServerRequestInterface $request): ResponseInterface
            {
                // There is a session, but the application refused its user.
                return $this->responses->createResponse(403);
            }
        };
        $middleware = new ZitadelGuardMiddleware($this->auth->guards->login(), $http);

        return $this->adapter->toSymfony($middleware->process($this->adapter->toPsr($request), $refused));
    }

    private function isCallback(Request $request): bool
    {
        // With the hosted login, the web components log the user in.
        return $request->getMethod() === 'GET'
            && rtrim($request->getPathInfo(), '/') === $this->callbackPath
            && !$this->auth->hosted;
    }
}
