<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests;

use Mcp\Schema\Prompt;
use Mcp\Schema\Request\CallToolRequest;
use Mcp\Schema\ResourceDefinition;
use Mcp\Schema\ResourceTemplate;
use Mcp\Schema\Tool;
use Mcp\Server\Authorization\AccessToken;
use Mcp\Server\Capability\Registry;
use Mcp\Server\RequestContext;
use Mcp\Server\Server;
use Mcp\Server\Session\InMemorySessionStore;
use Mcp\Server\Session\SessionInterface;
use Mcp\Server\Stateless\RequestStateCodec;
use Mcp\Server\Transport\StreamableHttpTransport;
use Nyholm\Psr7\Response;
use Psr\Http\Message\ResponseInterface;
use Psr\Http\Message\ServerRequestInterface;
use Psr\Http\Server\RequestHandlerInterface;
use Zitadel\Auth\Authzen\ZitadelCoazEvaluation;
use Zitadel\Auth\Authzen\ZitadelCoazEvaluatorInterface;
use Zitadel\Auth\Authzen\ZitadelCoazResource;
use Zitadel\Auth\Authzen\ZitadelEvaluation;
use Zitadel\Auth\Credential\ZitadelAccessToken;
use Zitadel\Auth\Grant\ZitadelTokenSet;
use Zitadel\Auth\Identifier\ZitadelResourceUrl;
use Zitadel\Auth\Identifier\ZitadelSessionId;
use Zitadel\Auth\Identifier\ZitadelUserId;
use Zitadel\Auth\Internal\Json;
use Zitadel\Auth\Permission\ZitadelAnswer;
use Zitadel\Auth\Policy\ZitadelLoginRule;
use Zitadel\Auth\Policy\ZitadelMcpEndpoint;
use Zitadel\Auth\Policy\ZitadelPolicy;
use Zitadel\Auth\Policy\ZitadelTeamRule;
use Zitadel\Auth\Session\ZitadelUserSession;

abstract class McpTestCase extends AuthTestCase
{
    private const array MCP_GATE = [
        'callers' => [
            'ada' => [
                'team' => 'acme',
                'roles' => [],
                'scopes' => [],
            ],
            'boss' => [
                'team' => 'acme',
                'roles' => [
                    'admin',
                ],
                'scopes' => [
                    'todos:delete',
                ],
            ],
        ],
        'visibility' => [
            'entries' => [
                'open' => [
                    'public' => true,
                ],
                'plain' => null,
                'admin' => [
                    'roles' => [
                        'admin',
                    ],
                ],
                'admin_shown' => [
                    'roles' => [
                        'admin',
                    ],
                    'visibleToEveryone' => true,
                ],
                'admin_hidden' => [
                    'roles' => [
                        'admin',
                    ],
                    'visibleToEveryone' => false,
                ],
                'team_shown' => [
                    'team' => [
                        'required' => true,
                    ],
                    'visibleToEveryone' => true,
                ],
                'scoped' => [
                    'scopes' => [
                        'todos:delete',
                    ],
                ],
                'plain_shown' => [
                    'visibleToEveryone' => true,
                ],
            ],
            'lists' => [
                [
                    'visibleToEveryone' => false,
                    'caller' => null,
                    'names' => [
                        'admin_shown',
                        'open',
                        'plain',
                        'plain_shown',
                        'team_shown',
                    ],
                ],
                [
                    'visibleToEveryone' => false,
                    'caller' => 'ada',
                    'names' => [
                        'admin_shown',
                        'open',
                        'plain',
                        'plain_shown',
                        'scoped',
                        'team_shown',
                    ],
                ],
                [
                    'visibleToEveryone' => false,
                    'caller' => 'boss',
                    'names' => [
                        'admin',
                        'admin_hidden',
                        'admin_shown',
                        'open',
                        'plain',
                        'plain_shown',
                        'scoped',
                        'team_shown',
                    ],
                ],
                [
                    'visibleToEveryone' => true,
                    'caller' => null,
                    'names' => [
                        'admin',
                        'admin_shown',
                        'open',
                        'plain',
                        'plain_shown',
                        'scoped',
                        'team_shown',
                    ],
                ],
                [
                    'visibleToEveryone' => true,
                    'caller' => 'ada',
                    'names' => [
                        'admin',
                        'admin_shown',
                        'open',
                        'plain',
                        'plain_shown',
                        'scoped',
                        'team_shown',
                    ],
                ],
                [
                    'visibleToEveryone' => true,
                    'caller' => 'boss',
                    'names' => [
                        'admin',
                        'admin_hidden',
                        'admin_shown',
                        'open',
                        'plain',
                        'plain_shown',
                        'scoped',
                        'team_shown',
                    ],
                ],
            ],
            'calls' => [
                [
                    'caller' => null,
                    'tool' => 'admin_shown',
                    'status' => 401,
                ],
                [
                    'caller' => null,
                    'tool' => 'plain_shown',
                    'status' => 401,
                ],
                [
                    'caller' => 'ada',
                    'tool' => 'admin_shown',
                    'status' => 403,
                ],
                [
                    'caller' => 'ada',
                    'tool' => 'admin',
                    'status' => 403,
                ],
                [
                    'caller' => 'ada',
                    'tool' => 'plain_shown',
                    'status' => 200,
                ],
                [
                    'caller' => 'boss',
                    'tool' => 'admin_shown',
                    'status' => 200,
                ],
            ],
            'malformed' => [
                [
                    'visibleToEveryone' => 'yes',
                ],
                [
                    'visibleToEveryone' => null,
                ],
                [
                    'public' => true,
                    'visibleToEveryone' => true,
                ],
            ],
        ],
        'policy' => [
            'entries' => [
                'open' => [
                    'rule' => [
                        'public' => true,
                    ],
                ],
                'plain' => [],
                'mapped' => [
                    'mapped' => true,
                ],
                'public_mapped' => [
                    'rule' => [
                        'public' => true,
                    ],
                    'mapped' => true,
                ],
                'mapped_shown' => [
                    'rule' => [
                        'visibleToEveryone' => true,
                    ],
                    'mapped' => true,
                ],
                'admin' => [
                    'rule' => [
                        'roles' => [
                            'admin',
                        ],
                    ],
                ],
                'admin_shown' => [
                    'rule' => [
                        'roles' => [
                            'admin',
                        ],
                        'visibleToEveryone' => true,
                    ],
                ],
                'plain_hidden' => [
                    'rule' => [
                        'visibleToEveryone' => false,
                    ],
                ],
            ],
            'anonymousLists' => [
                [
                    'visibleToEveryone' => false,
                    'names' => [
                        'admin_shown',
                        'mapped_shown',
                        'open',
                        'plain',
                    ],
                ],
                [
                    'visibleToEveryone' => true,
                    'names' => [
                        'admin',
                        'admin_shown',
                        'mapped',
                        'mapped_shown',
                        'open',
                        'plain',
                        'public_mapped',
                    ],
                ],
            ],
            'anonymousCalls' => [
                [
                    'name' => 'plain',
                    'status' => 401,
                ],
                [
                    'name' => 'mapped',
                    'status' => 401,
                ],
                [
                    'name' => 'public_mapped',
                    'status' => 401,
                ],
                [
                    'name' => 'mapped_shown',
                    'status' => 401,
                ],
                [
                    'name' => 'open',
                    'status' => 200,
                ],
            ],
        ],
        'sessions' => [
            [
                'name' => 'the first token claims a session without one',
                'opener' => null,
                'requests' => [
                    [
                        'caller' => null,
                        'method' => 'tools/list',
                        'status' => 200,
                    ],
                    [
                        'caller' => 'ada',
                        'method' => 'tools/call',
                        'status' => 200,
                    ],
                    [
                        'caller' => 'ada',
                        'method' => 'tools/list',
                        'status' => 200,
                    ],
                    [
                        'caller' => 'boss',
                        'method' => 'tools/list',
                        'status' => 404,
                    ],
                    [
                        'caller' => null,
                        'method' => 'tools/list',
                        'status' => 404,
                    ],
                    [
                        'caller' => null,
                        'method' => 'tools/call',
                        'status' => 401,
                    ],
                    [
                        'caller' => 'ada',
                        'method' => 'tools/call',
                        'status' => 200,
                    ],
                ],
            ],
            [
                'name' => 'a session opened with a token',
                'opener' => 'ada',
                'requests' => [
                    [
                        'caller' => 'boss',
                        'method' => 'tools/list',
                        'status' => 404,
                    ],
                    [
                        'caller' => null,
                        'method' => 'tools/list',
                        'status' => 404,
                    ],
                    [
                        'caller' => null,
                        'method' => 'tools/call',
                        'status' => 401,
                    ],
                    [
                        'caller' => 'ada',
                        'method' => 'tools/list',
                        'status' => 200,
                    ],
                ],
            ],
        ],
        'streams' => [
            [
                'opener' => null,
                'caller' => null,
                'method' => 'GET',
                'status' => 200,
            ],
            [
                'opener' => null,
                'caller' => null,
                'method' => 'DELETE',
                'status' => 204,
            ],
            [
                'opener' => 'ada',
                'caller' => null,
                'method' => 'GET',
                'status' => 404,
            ],
            [
                'opener' => 'ada',
                'caller' => null,
                'method' => 'DELETE',
                'status' => 404,
            ],
            [
                'opener' => 'ada',
                'caller' => 'boss',
                'method' => 'DELETE',
                'status' => 404,
            ],
        ],
        'uris' => [
            'resources' => [
                'https://tools.example/secret' => [
                    'roles' => [
                        'admin',
                    ],
                ],
                'note://vault/secret' => [
                    'roles' => [
                        'admin',
                    ],
                ],
                'file:///docs/admin' => [
                    'roles' => [
                        'admin',
                    ],
                ],
                'http://tools.example/plain' => [
                    'roles' => [
                        'admin',
                    ],
                ],
                'https://[::1]/secret' => [
                    'roles' => [
                        'admin',
                    ],
                ],
                'doc://list' => null,
            ],
            'templates' => [
                'doc://{+path}',
                'https://{+rest}',
                'http://{+rest}',
                'note://{+rest}',
                'file://{+rest}',
            ],
            'cases' => [
                [
                    'caller' => 'ada',
                    'uri' => 'doc://a%20b',
                    'status' => 200,
                ],
                [
                    'caller' => 'ada',
                    'uri' => 'doc://a%3Ab',
                    'status' => 200,
                ],
                [
                    'caller' => 'ada',
                    'uri' => 'doc://list',
                    'status' => 200,
                ],
                [
                    'caller' => 'ada',
                    'uri' => 'doc://list?page=2',
                    'status' => 403,
                ],
                [
                    'caller' => 'ada',
                    'uri' => 'https://tools.example/other',
                    'status' => 200,
                ],
                [
                    'caller' => 'boss',
                    'uri' => 'https://tools.example/secret',
                    'status' => 200,
                ],
                [
                    'caller' => 'ada',
                    'uri' => 'https://tools.example/secret',
                    'status' => 403,
                ],
                [
                    'caller' => 'ada',
                    'uri' => 'https://tools.example./secret',
                    'status' => 403,
                ],
                [
                    'caller' => 'ada',
                    'uri' => 'https://u@tools.example/secret',
                    'status' => 403,
                ],
                [
                    'caller' => 'ada',
                    'uri' => 'https://tools.example:443/secret',
                    'status' => 403,
                ],
                [
                    'caller' => 'ada',
                    'uri' => 'https://u@tools.example.:443/secret',
                    'status' => 403,
                ],
                [
                    'caller' => 'ada',
                    'uri' => 'https://tools.example:/secret',
                    'status' => 403,
                ],
                [
                    'caller' => 'ada',
                    'uri' => 'https://tools.example:0443/secret',
                    'status' => 403,
                ],
                [
                    'caller' => 'ada',
                    'uri' => 'file://u@/docs/admin',
                    'status' => 403,
                ],
                [
                    'caller' => 'ada',
                    'uri' => 'https://u:pw@tools.example/secret/',
                    'status' => 403,
                ],
                [
                    'caller' => 'ada',
                    'uri' => 'http://tools.example:80/plain',
                    'status' => 403,
                ],
                [
                    'caller' => 'ada',
                    'uri' => 'https://[::1]:443/secret',
                    'status' => 403,
                ],
                [
                    'caller' => 'ada',
                    'uri' => 'https://tools.example:8443/secret',
                    'status' => 200,
                ],
                [
                    'caller' => 'ada',
                    'uri' => 'https://tools.example.org/secret',
                    'status' => 200,
                ],
                [
                    'caller' => 'ada',
                    'uri' => 'note://vault./secret',
                    'status' => 403,
                ],
                [
                    'caller' => 'ada',
                    'uri' => 'note://u@vault/secret',
                    'status' => 403,
                ],
                [
                    'caller' => 'ada',
                    'uri' => 'note://vault/other',
                    'status' => 200,
                ],
            ],
        ],
        'noAnonymousListing' => [
            'method' => 'tools/list',
            'status' => 401,
        ],
        'addresses' => [
            [
                'resource' => 'https://tools.example.com:443/mcp',
                'allowed' => [],
                'host' => 'tools.example.com',
                'origin' => 'https://tools.example.com',
                'status' => 204,
            ],
            [
                'resource' => 'https://tools.example.com/mcp',
                'allowed' => [],
                'host' => 'tools.example.com:443',
                'origin' => 'https://tools.example.com:443',
                'status' => 204,
            ],
            [
                'resource' => 'http://localhost:80/mcp',
                'allowed' => [],
                'host' => 'localhost',
                'origin' => 'http://localhost',
                'status' => 204,
            ],
            [
                'resource' => 'https://tools.example.com/mcp',
                'allowed' => [
                    'https://app.example.com:443',
                ],
                'host' => 'tools.example.com',
                'origin' => 'https://app.example.com',
                'status' => 204,
            ],
            [
                'resource' => 'https://tools.example.com/mcp',
                'allowed' => [
                    'http://app.example.com',
                ],
                'host' => 'tools.example.com',
                'origin' => 'http://app.example.com:80',
                'status' => 204,
            ],
            [
                'resource' => 'https://tools.example.com/mcp',
                'allowed' => [
                    'https://app.example.com:8443',
                ],
                'host' => 'tools.example.com',
                'origin' => 'https://app.example.com',
                'status' => 403,
            ],
            [
                'resource' => 'https://tools.example.com:443/mcp',
                'allowed' => [],
                'host' => 'other.example.com',
                'origin' => 'https://tools.example.com',
                'status' => 421,
            ],
        ],
    ];

    protected const string URL = 'https://mcp.example.com/mcp';

    /** @var list<string> the questions that the decision point got */
    protected array $asked = [];

    /** Refuses every action or resource called `secret`. */
    protected function decider(): ZitadelCoazEvaluatorInterface
    {
        $record = function (string $line): void {
            $this->asked[] = $line;
        };

        return new readonly class ($record) implements ZitadelCoazEvaluatorInterface {
            /** @param \Closure(string): void $record */
            public function __construct(private \Closure $record) {}

            #[\Override]
            public function evaluate(array $evaluations): array
            {
                return array_map(function (ZitadelEvaluation $e): ZitadelAnswer {
                    ($this->record)($e->action . ' ' . $e->resource->id);

                    return new ZitadelAnswer($e->action !== 'secret' && !str_contains($e->resource->id, 'secret'));
                }, $evaluations);
            }
        };
    }

    protected function catalog(): Registry
    {
        $secret = [ZitadelPolicy::COAZ_KEY => (new ZitadelPolicy(coaz: [new ZitadelCoazEvaluation('secret', new ZitadelCoazResource('doc', 'x'))]))->meta()[ZitadelPolicy::COAZ_KEY]];
        $rules = [
            'plain' => [],
            'mapped' => $secret,
            'open' => [...\Zitadel\Auth\Policy\create(new ZitadelPolicy(public: true)), ...$secret],
            'public' => \Zitadel\Auth\Policy\create(new ZitadelPolicy(public: true)),
            'admin' => \Zitadel\Auth\Policy\scopes('admin:all'),
            'roled' => \Zitadel\Auth\Policy\roles('admin'),
        ];
        $registry = new Registry();
        foreach ($rules as $name => $meta) {
            $registry->registerTool(
                new Tool($name, null, ['type' => 'object', 'properties' => [], 'required' => []], null, null, meta: $meta === [] ? null : $meta),
                static fn(): string => 'ran',
            );
            $registry->registerPrompt(new Prompt($name, meta: $meta === [] ? null : $meta), static fn(): string => '');
            $registry->registerResource(new ResourceDefinition('doc://' . $name, $name, meta: $meta === [] ? null : $meta), static fn(): string => '');
        }
        $registry->registerResourceTemplate(new ResourceTemplate('db://{id}', 'any'), static fn(): string => '');
        $registry->registerResourceTemplate(new ResourceTemplate('db://secret/{id}', 'sec', meta: \Zitadel\Auth\Policy\roles('admin')), static fn(): string => '');

        return $registry;
    }

    /** @param list<string> $origins */
    protected function guard(?ZitadelCoazEvaluatorInterface $decider = null, bool $listing = false, array $origins = []): ZitadelMcpEndpoint
    {
        return new ZitadelMcpEndpoint($this->auth(), $this->catalog(), new ZitadelResourceUrl(self::URL), anonymousListing: $listing, decider: $decider, origins: $origins);
    }

    /** @param array<string, mixed> $claims */
    protected function bearer(array $claims = []): string
    {
        $now = $this->clock->now()->getTimestamp();

        return $this->issuer->sign([...['aud' => self::URL, 'sub' => 'u', 'auth_time' => $now], ...$claims], $now);
    }

    /** @param array<array-key, mixed> $params */
    protected function send(ZitadelMcpEndpoint $endpoint, ?string $token, string $method, array $params = [], ?ResponseInterface $answer = null): ResponseInterface
    {
        $body = json_encode(['jsonrpc' => '2.0', 'id' => 1, 'method' => $method, 'params' => (object) $params], JSON_THROW_ON_ERROR | JSON_UNESCAPED_SLASHES);
        $request = $this->message($body);
        if ($token !== null) {
            $request = $request->withHeader('Authorization', 'Bearer ' . $token);
        }
        $handler = new readonly class ($answer ?? new Response(200, [], 'passed')) implements RequestHandlerInterface {
            public function __construct(private ResponseInterface $answer) {}

            #[\Override]
            public function handle(ServerRequestInterface $request): ResponseInterface
            {
                return $this->answer;
            }
        };

        return $endpoint->process($request, $handler);
    }

    protected function endpoint(bool $listing = false, ?ZitadelCoazEvaluatorInterface $decider = null, bool $broken = false): ZitadelMcpEndpoint
    {
        $registry = new Registry();
        $tools = [
            'open' => [],
            'public' => \Zitadel\Auth\Policy\create(new ZitadelPolicy(public: true)),
            'scoped' => \Zitadel\Auth\Policy\create(new ZitadelPolicy(['todos:delete'])),
            'roled' => \Zitadel\Auth\Policy\create(new ZitadelPolicy(roles: ['admin'])),
            'teamed' => \Zitadel\Auth\Policy\create(new ZitadelPolicy(team: new ZitadelTeamRule('teamId'))),
            'strong' => \Zitadel\Auth\Policy\create(new ZitadelPolicy(login: new ZitadelLoginRule(mfa: true))),
            'broken' => [ZitadelPolicy::KEY => ['rolez' => []]],
        ];
        foreach ($tools as $name => $meta) {
            $registry->registerTool(
                new Tool($name, null, ['type' => 'object', 'properties' => [], 'required' => []], null, null, meta: $meta === [] ? null : $meta),
                static fn(): string => '',
            );
        }
        // The broken rule would also break the discovery document.
        $registry->unregisterTool('broken');
        $entry = new Tool('broken', null, ['type' => 'object', 'properties' => [], 'required' => []], null, null, meta: $tools['broken']);
        if ($broken) {
            $registry->registerTool($entry, static fn(): string => '');
        }

        return new ZitadelMcpEndpoint($this->auth(), $registry, new ZitadelResourceUrl(self::URL), anonymousListing: $listing, bodyLimit: 65_536, decider: $decider);
    }

    protected function message(string $body): ServerRequestInterface
    {
        return $this->request(method: 'POST')
            ->withHeader('Host', 'mcp.example.com')
            ->withBody($this->factory->createStream($body));
    }

    /**
     * @param array<string, mixed> $arguments
     * @param array<string, mixed> $claims
     */
    protected function call(string $tool, array $arguments, array $claims = []): ServerRequestInterface
    {
        $now = $this->clock->now()->getTimestamp();
        $token = $this->issuer->sign([...['aud' => self::URL, 'sub' => 'u', 'auth_time' => $now, 'scope' => 'x'], ...$claims], $now);
        $body = json_encode(['jsonrpc' => '2.0', 'id' => 1, 'method' => 'tools/call', 'params' => ['name' => $tool, 'arguments' => $arguments]], JSON_THROW_ON_ERROR | JSON_UNESCAPED_SLASHES | JSON_PRESERVE_ZERO_FRACTION);

        return $this->message($body)->withHeader('Authorization', 'Bearer ' . $token);
    }

    protected function handler(?ServerRequestInterface &$seen): RequestHandlerInterface
    {
        return new class ($seen) implements RequestHandlerInterface {
            public function __construct(private ?ServerRequestInterface &$seen) {}

            public function handle(ServerRequestInterface $request): ResponseInterface
            {
                $this->seen = $request;

                return new Response();
            }
        };
    }

    protected function context(string $user, bool $urlMode = false): RequestContext
    {
        $token = new AccessToken([], ['sub' => $user]);
        $codec = new RequestStateCodec(str_repeat('s', 32));
        $session = self::createStub(SessionInterface::class);
        $session->method('get')->willReturnCallback(static fn(string $key): mixed => match ($key) {
            AccessToken::class => $token,
            RequestStateCodec::class => $codec,
            'client_capabilities' => $urlMode ? ['elicitation' => ['url' => []]] : null,
            default => null,
        });

        return new RequestContext($session, new CallToolRequest('open', ['b' => 1])->withId(1));
    }

    protected function session(string $user): ZitadelUserSession
    {
        return new ZitadelUserSession(
            new ZitadelSessionId('s'),
            new ZitadelUserId($user),
            new ZitadelTokenSet(new ZitadelAccessToken('a')),
            0,
            0,
            $this->clock,
        );
    }

    protected function tokenOf(mixed $name): ?string
    {
        if ($name === null) {
            return null;
        }
        $name = self::text($name);
        $caller = self::map(self::map(self::MCP_GATE['callers'])[$name] ?? null);
        $team = self::text($caller['team']);
        $roles = [];
        foreach (Json::strings($caller['roles']) as $role) {
            $roles[$role] = [$team => $team];
        }

        return $this->bearer([
            'sub' => $name,
            'scope' => implode(' ', Json::strings($caller['scopes'])),
            'urn:zitadel:iam:user:resourceowner:id' => $team,
            ...($roles === [] ? [] : ['urn:zitadel:iam:org:project:roles' => $roles]),
        ]);
    }

    /** @return array<array-key, mixed> */
    protected static function map(mixed $value): array
    {
        return Json::map($value) ?? throw new \RuntimeException('The vector holds no object.');
    }

    /** @return string the text of a value that holds text */
    protected static function text(mixed $value): string
    {
        return is_string($value) ? $value : throw new \RuntimeException('The vector holds no text.');
    }

    /** @return list<array<array-key, mixed>> */
    protected static function entries(mixed $value): array
    {
        return array_values(array_map(self::map(...), is_array($value) ? $value : throw new \RuntimeException('The vector holds no list.')));
    }

    /** @param class-string<\Throwable> $class */
    protected function throws(string $class, \Closure $job): void
    {
        try {
            $job();
        } catch (\Throwable $e) {
            self::assertInstanceOf($class, $e);

            return;
        }
        self::fail('Nothing threw ' . $class);
    }

    /** A rule of a tool, prompt or resource. */
    protected function tool(string $name, mixed $rule = null, mixed $mapping = null): Tool
    {
        $meta = [...($rule === null ? [] : ($rule instanceof ZitadelPolicy ? $rule->meta() : [ZitadelPolicy::KEY => $rule])), ...($mapping === null ? [] : [ZitadelPolicy::COAZ_KEY => $mapping])];

        return new Tool($name, null, ['type' => 'object', 'properties' => [], 'required' => []], null, null, meta: $meta === [] ? null : $meta);
    }

    /**
     * One request through the endpoint and the server of the SDK.
     *
     * @param array<string, string> $headers
     * @param array<array-key, mixed>|null $message
     */
    protected function exchange(
        Server $server,
        ZitadelMcpEndpoint $endpoint,
        ?string $token,
        ?array $message,
        array $headers = [],
        string $method = 'POST',
    ): ResponseInterface {
        $request = $this->message($message === null ? '' : json_encode($message, JSON_THROW_ON_ERROR | JSON_UNESCAPED_SLASHES))
            ->withMethod($method)
            ->withHeader('Content-Type', 'application/json')
            ->withHeader('Accept', 'application/json, text/event-stream');
        foreach ($token === null ? $headers : [...$headers, 'Authorization' => 'Bearer ' . $token] as $name => $value) {
            $request = $request->withHeader($name, $value);
        }

        return $server->run(new StreamableHttpTransport($request, $this->factory, $this->factory, middleware: [$endpoint]));
    }

    protected function server(Registry $registry, int $page = 50): Server
    {
        return Server::builder()->setServerInfo('t', '1')->setRegistry($registry)->setPaginationLimit($page)
            ->setSession(new InMemorySessionStore(clock: $this->clock))->build();
    }

    /** @return array<string, mixed> */
    protected static function initialize(): array
    {
        return ['jsonrpc' => '2.0', 'id' => 1, 'method' => 'initialize', 'params' => [
            'protocolVersion' => '2025-11-25', 'capabilities' => new \stdClass(), 'clientInfo' => ['name' => 'c', 'version' => '1'],
        ]];
    }

    /**
     * @param array<array-key, mixed> $params
     * @return array<string, mixed>
     */
    protected static function rpc(string $method, array $params = []): array
    {
        return ['jsonrpc' => '2.0', 'id' => 2, 'method' => $method, 'params' => (object) $params];
    }

    /**
     * Opens a session with the token and sends one message in it.
     *
     * @param array<array-key, mixed> $params
     */
    protected function ask(Server $server, ZitadelMcpEndpoint $endpoint, ?string $token, string $method, array $params = []): ResponseInterface
    {
        $session = $this->exchange($server, $endpoint, $token, self::initialize())->getHeaderLine('Mcp-Session-Id');

        return $this->exchange($server, $endpoint, $token, self::rpc($method, $params), $session === '' ? [] : ['Mcp-Session-Id' => $session]);
    }

    /** @return list<string> the names in a list answer */
    protected static function listed(ResponseInterface $response, string $member = 'tools', string $key = 'name'): array
    {
        $body = Json::object((string) $response->getBody());
        self::assertIsArray($body);
        $entries = self::map($body['result'] ?? null)[$member] ?? null;
        self::assertIsArray($entries, (string) $response->getBody());
        $names = [];
        foreach ($entries as $entry) {
            $names[] = self::text(self::map($entry)[$key] ?? null);
        }
        sort($names);

        return $names;
    }

    /**
     * The name of a row: its key, or its first value when the provider names none.
     *
     * @param array<array-key, mixed> $row
     */
    protected static function named(mixed $key, array $row): string
    {
        if (is_string($key)) {
            return $key;
        }

        return (string) json_encode([$key, array_first($row)], JSON_UNESCAPED_SLASHES | JSON_PARTIAL_OUTPUT_ON_ERROR);
    }
}
