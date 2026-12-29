<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests;

use Nyholm\Psr7\Response;
use Nyholm\Psr7\ServerRequest;
use Psr\Http\Message\RequestInterface;
use Psr\Http\Message\ResponseInterface;
use Psr\Http\Message\ServerRequestInterface;
use Psr\Http\Server\RequestHandlerInterface;
use Zitadel\Auth\Config\ZitadelAuthConfig;
use Zitadel\Auth\Config\ZitadelSignInOptions;
use Zitadel\Auth\Credential\ZitadelSecret;
use Zitadel\Auth\Dialect\ZitadelPrincipal;
use Zitadel\Auth\Identifier\ZitadelProjectId;
use Zitadel\Auth\Port\ZitadelHttpClient;
use Zitadel\Auth\Session\ZitadelHostedSession;
use Zitadel\Auth\Testkit\ZitadelScriptedTransport;
use Zitadel\Auth\ZitadelAuth;
use Zitadel\Auth\ZitadelAuthOptions;

/**
 * An application in the hosted mode with a ZITADEL in memory, for the project `abc`. The token
 * `live` names a session of the project, `other` one of another project, and every other token
 * is refused.
 */
trait HostedFixture
{
    protected const string SERVER = 'https://id.example.com';
    protected const string OWN = '__Host-zitadel_session_abc';
    protected const string SHARED = '__Host-zitadel_session';
    protected const string ME = '/api/v1/projects/abc/sessions/me';

    private ?ZitadelScriptedTransport $transport = null;

    /** @var (\Closure(RequestInterface): ?ResponseInterface)|null answers instead of the default */
    private ?\Closure $override = null;

    private function server(): ZitadelScriptedTransport
    {
        return $this->transport ??= new ZitadelScriptedTransport(function (RequestInterface $request): ResponseInterface {
            $answer = $this->override === null ? null : ($this->override)($request);
            if ($answer !== null) {
                return $answer;
            }
            $token = preg_match('/__Host-zitadel_session=([^;]*)/', $request->getHeaderLine('Cookie'), $m) === 1 ? $m[1] : '';
            $path = $request->getUri()->getPath();

            return match (true) {
                $path === self::ME . '/csrf' => self::json(200, ['csrf_token' => 'csrf']),
                $path === self::ME && $request->getMethod() === 'DELETE' => new Response(204),
                $path === self::ME && $token === 'live' => self::json(200, $this->live()),
                $path === self::ME && $token === 'other' => self::json(403, ['code' => 'sess.project_mismatch']),
                $path === self::ME => self::json(401, ['code' => 'auth.unauthorized']),
                default => self::json(200, []),
            };
        });
    }

    /** @return array<string, mixed> the answer for a session of the project */
    private function live(): array
    {
        return [
            'session_id' => 's-1',
            'project_id' => 'abc',
            'user_id' => 'ada',
            'user' => ['identifier' => 'ada@example.com', 'identifier_property' => 'email', 'display' => 'Ada'],
        ];
    }

    private static function json(int $status, mixed $body): Response
    {
        return new Response($status, ['Content-Type' => 'application/json'], is_string($body) ? $body : json_encode((object) $body, JSON_THROW_ON_ERROR));
    }

    private function transportHttp(): ZitadelHttpClient
    {
        return ZitadelHttpClient::from($this->server(), $this->factory);
    }

    private function hostedConfig(string $loginPath = '/login', ?ZitadelSignInOptions $signIn = null, bool $trust = false): ZitadelAuthConfig
    {
        return new ZitadelAuthConfig(
            self::SERVER,
            projectId: new ZitadelProjectId('abc'),
            projectSecret: new ZitadelSecret('project-secret'),
            loginPath: $loginPath,
            signIn: $signIn,
            trustForwardedHeaders: $trust,
        );
    }

    private function hostedAuth(?ZitadelAuthConfig $config = null): ZitadelAuth
    {
        return new ZitadelAuth(
            $config ?? $this->hostedConfig(),
            $this->transportHttp(),
            $this->cache,
            new ZitadelAuthOptions(clock: $this->clock),
        );
    }

    private function source(): ZitadelHostedSession
    {
        return new ZitadelHostedSession(
            new ZitadelProjectId('abc'),
            new ZitadelSecret('project-secret'),
            $this->transportHttp(),
            $this->clock,
            new \Zitadel\Auth\Identifier\ZitadelIssuer(self::SERVER),
        );
    }

    /**
     * @param array<string, string> $cookies
     * @param array<string, string> $headers
     */
    private function browse(string $method = 'GET', string $target = '/', array $cookies = [], array $headers = []): ServerRequest
    {
        $pairs = [];
        foreach ($cookies as $name => $value) {
            $pairs[] = $name . '=' . $value;
        }
        if ($pairs !== []) {
            $headers['Cookie'] = implode('; ', $pairs);
        }
        $url = str_starts_with($target, 'http') ? $target : 'https://app.example.com' . $target;
        $request = new ServerRequest($method, $url, $headers, null, '1.1', ['REMOTE_ADDR' => '192.0.2.1']);
        parse_str($request->getUri()->getQuery(), $query);

        return $request->withCookieParams($cookies)->withQueryParams($query);
    }

    private function sent(int $index = -1): RequestInterface
    {
        $request = array_slice($this->server()->requests, $index, 1)[0] ?? null;
        self::assertNotNull($request);

        return $request;
    }

    /** A page that says who is logged in. */
    private static function page(): RequestHandlerInterface
    {
        return new class implements RequestHandlerInterface {
            public function handle(ServerRequestInterface $request): ResponseInterface
            {
                $principal = $request->getAttribute(ZitadelPrincipal::class);

                return new Response(200, [], $principal instanceof ZitadelPrincipal ? $principal->id->value : 'visitor');
            }
        };
    }
}
