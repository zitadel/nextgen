<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Policy;

use Mcp\Schema\Prompt;
use Mcp\Schema\ResourceDefinition;
use Mcp\Schema\ResourceTemplate;
use Mcp\Schema\Tool;
use Mcp\Server\Authorization\AccessToken;
use Mcp\Server\Capability\Registry;
use Mcp\Server\Server;
use Mcp\Server\Session\InMemorySessionStore;
use Mcp\Server\Transport\StreamableHttpTransport;
use Nyholm\Psr7\Request;
use Nyholm\Psr7\Response;
use OpenTelemetry\API\Instrumentation\Configurator;
use OpenTelemetry\SDK\Trace\SpanDataInterface;
use OpenTelemetry\SDK\Trace\SpanExporter\InMemoryExporter;
use OpenTelemetry\SDK\Trace\SpanProcessor\SimpleSpanProcessor;
use OpenTelemetry\SDK\Trace\TracerProvider;
use PHPUnit\Framework\Attributes\DataProvider;
use Psr\Http\Message\ResponseInterface;
use Psr\Http\Message\ServerRequestInterface;
use Psr\Http\Server\RequestHandlerInterface;
use Zitadel\Auth\Authzen\ZitadelAuthZenDecider;
use Zitadel\Auth\Authzen\ZitadelCoazEvaluation;
use Zitadel\Auth\Authzen\ZitadelCoazResource;
use Zitadel\Auth\Credential\ZitadelAccessToken;
use Zitadel\Auth\Credential\ZitadelSealer;
use Zitadel\Auth\Credential\ZitadelSecret;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Failure\ZitadelErrorCode;
use Zitadel\Auth\Identifier\ZitadelResourceUrl;
use Zitadel\Auth\Identifier\ZitadelScope;
use Zitadel\Auth\Internal\Json;
use Zitadel\Auth\Policy\ZitadelMcpEndpoint;
use Zitadel\Auth\Policy\ZitadelPolicy;
use Zitadel\Auth\Policy\ZitadelProof;
use Zitadel\Auth\Proof\ZitadelDPoPChecker;
use Zitadel\Auth\Proof\ZitadelDPoPSender;
use Zitadel\Auth\Proof\ZitadelProofCheckerInterface;
use Zitadel\Auth\Proof\ZitadelReplayGuard;
use Zitadel\Auth\Telemetry\ZitadelAttributes;
use Zitadel\Auth\Tests\DpopKeys;
use Zitadel\Auth\Tests\McpTestCase;
use Zitadel\Auth\ZitadelAuth;

final class EndpointTest extends McpTestCase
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

    private const array MCP = [
        'rules' => [
            'open' => [
                'public' => true,
            ],
            'plain' => null,
            'admin' => [
                'roles' => [
                    'admin',
                    'owner',
                ],
            ],
            'scoped' => [
                'scopes' => [
                    'todos:delete',
                ],
            ],
            'strong' => [
                'login' => [
                    'mfa' => true,
                ],
            ],
            'team' => [
                'team' => [
                    'argument' => 'team_id',
                ],
            ],
            'broken' => [
                'public' => 'yes',
            ],
        ],
        'callers' => [
            'ada' => [
                'team' => 'acme',
                'roles' => [],
                'scopes' => [],
                'mfa' => false,
            ],
            'boss' => [
                'team' => 'acme',
                'roles' => [
                    'admin',
                    'owner',
                ],
                'scopes' => [
                    'todos:delete',
                ],
                'mfa' => true,
            ],
            'lead' => [
                'team' => 'acme',
                'roles' => [
                    'owner',
                ],
                'scopes' => [],
                'mfa' => false,
            ],
        ],
        'malformedRules' => [
            [
                'rols' => [
                    'a',
                ],
            ],
            [
                'public' => 'false',
            ],
            [
                'roles' => [
                    '',
                ],
            ],
            [
                'login' => [
                    'maxAgeSeconds' => 0,
                ],
            ],
            [
                'callers' => [],
            ],
            [
                'callers' => [
                    'robot',
                ],
            ],
            [
                'public' => true,
                'roles' => [
                    'a',
                ],
            ],
            'public',
            null,
        ],
        'cases' => [
            [
                'name' => 'list without a token',
                'caller' => null,
                'status' => 200,
                'body' => [
                    'jsonrpc' => '2.0',
                    'id' => 1,
                    'method' => 'tools/list',
                ],
                'contains' => 'open',
            ],
            [
                'name' => 'public without a token',
                'caller' => null,
                'status' => 200,
                'body' => [
                    'jsonrpc' => '2.0',
                    'id' => 1,
                    'method' => 'tools/call',
                    'params' => [
                        'name' => 'open',
                        'arguments' => [],
                    ],
                ],
            ],
            [
                'name' => 'no token',
                'caller' => null,
                'status' => 401,
                'body' => [
                    'jsonrpc' => '2.0',
                    'id' => 1,
                    'method' => 'tools/call',
                    'params' => [
                        'name' => 'plain',
                        'arguments' => [],
                    ],
                ],
                'contains' => 'resource_metadata',
            ],
            [
                'name' => 'unknown tool without a token',
                'caller' => null,
                'status' => 401,
                'body' => [
                    'jsonrpc' => '2.0',
                    'id' => 1,
                    'method' => 'tools/call',
                    'params' => [
                        'name' => 'nope',
                        'arguments' => [],
                    ],
                ],
            ],
            [
                'name' => 'token',
                'caller' => 'ada',
                'status' => 200,
                'body' => [
                    'jsonrpc' => '2.0',
                    'id' => 1,
                    'method' => 'tools/call',
                    'params' => [
                        'name' => 'plain',
                        'arguments' => [],
                    ],
                ],
            ],
            [
                'name' => 'no role',
                'caller' => 'ada',
                'status' => 403,
                'body' => [
                    'jsonrpc' => '2.0',
                    'id' => 1,
                    'method' => 'tools/call',
                    'params' => [
                        'name' => 'admin',
                        'arguments' => [],
                    ],
                ],
            ],
            [
                'name' => 'role',
                'caller' => 'boss',
                'status' => 200,
                'body' => [
                    'jsonrpc' => '2.0',
                    'id' => 1,
                    'method' => 'tools/call',
                    'params' => [
                        'name' => 'admin',
                        'arguments' => [],
                    ],
                ],
            ],
            [
                'name' => 'one of the two roles',
                'caller' => 'lead',
                'status' => 403,
                'body' => [
                    'jsonrpc' => '2.0',
                    'id' => 1,
                    'method' => 'tools/call',
                    'params' => [
                        'name' => 'admin',
                        'arguments' => [],
                    ],
                ],
            ],
            [
                'name' => 'no scope',
                'caller' => 'ada',
                'status' => 403,
                'body' => [
                    'jsonrpc' => '2.0',
                    'id' => 1,
                    'method' => 'tools/call',
                    'params' => [
                        'name' => 'scoped',
                        'arguments' => [],
                    ],
                ],
                'contains' => 'insufficient_scope',
            ],
            [
                'name' => 'scope',
                'caller' => 'boss',
                'status' => 200,
                'body' => [
                    'jsonrpc' => '2.0',
                    'id' => 1,
                    'method' => 'tools/call',
                    'params' => [
                        'name' => 'scoped',
                        'arguments' => [],
                    ],
                ],
            ],
            [
                'name' => 'weak login',
                'caller' => 'ada',
                'status' => 401,
                'body' => [
                    'jsonrpc' => '2.0',
                    'id' => 1,
                    'method' => 'tools/call',
                    'params' => [
                        'name' => 'strong',
                        'arguments' => [],
                    ],
                ],
                'contains' => 'insufficient_user_authentication',
            ],
            [
                'name' => 'strong login',
                'caller' => 'boss',
                'status' => 200,
                'body' => [
                    'jsonrpc' => '2.0',
                    'id' => 1,
                    'method' => 'tools/call',
                    'params' => [
                        'name' => 'strong',
                        'arguments' => [],
                    ],
                ],
            ],
            [
                'name' => 'own team',
                'caller' => 'ada',
                'status' => 200,
                'body' => [
                    'jsonrpc' => '2.0',
                    'id' => 1,
                    'method' => 'tools/call',
                    'params' => [
                        'name' => 'team',
                        'arguments' => [
                            'team_id' => 'acme',
                        ],
                    ],
                ],
            ],
            [
                'name' => 'other team',
                'caller' => 'ada',
                'status' => 403,
                'body' => [
                    'jsonrpc' => '2.0',
                    'id' => 1,
                    'method' => 'tools/call',
                    'params' => [
                        'name' => 'team',
                        'arguments' => [
                            'team_id' => 'evil',
                        ],
                    ],
                ],
            ],
            [
                'name' => 'unknown tool',
                'caller' => 'ada',
                'status' => 403,
                'body' => [
                    'jsonrpc' => '2.0',
                    'id' => 1,
                    'method' => 'tools/call',
                    'params' => [
                        'name' => 'nope',
                        'arguments' => [],
                    ],
                ],
            ],
            [
                'name' => 'unknown resource subscription',
                'caller' => 'ada',
                'status' => 403,
                'body' => [
                    'jsonrpc' => '2.0',
                    'id' => 1,
                    'method' => 'subscriptions/listen',
                    'params' => [
                        'notifications' => [
                            'resourceSubscriptions' => [
                                'todo://x',
                            ],
                        ],
                    ],
                ],
            ],
            [
                'name' => 'unknown completion reference',
                'caller' => 'ada',
                'status' => 403,
                'body' => [
                    'jsonrpc' => '2.0',
                    'id' => 1,
                    'method' => 'completion/complete',
                    'params' => [
                        'ref' => [
                            'type' => 'ref/other',
                        ],
                    ],
                ],
            ],
            [
                'name' => 'subscribe to unknown resource',
                'caller' => 'ada',
                'status' => 403,
                'body' => [
                    'jsonrpc' => '2.0',
                    'id' => 1,
                    'method' => 'resources/subscribe',
                    'params' => [
                        'uri' => 'todo://x',
                    ],
                ],
            ],
            [
                'name' => 'broken rule',
                'caller' => 'ada',
                'status' => 500,
                'body' => [
                    'jsonrpc' => '2.0',
                    'id' => 1,
                    'method' => 'tools/call',
                    'params' => [
                        'name' => 'broken',
                        'arguments' => [],
                    ],
                ],
            ],
            [
                'name' => 'repeated key',
                'caller' => 'boss',
                'status' => 400,
                'request' => '{"jsonrpc":"2.0","id":1,"method":"ping","method":"tools/call"}',
            ],
            [
                'name' => 'key in another case',
                'caller' => 'boss',
                'status' => 400,
                'request' => '{"jsonrpc":"2.0","id":1,"Method":"tools/call"}',
            ],
            [
                'name' => 'name in another case',
                'caller' => 'boss',
                'status' => 400,
                'request' => '{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"NAME":"admin"}}',
            ],
            [
                'name' => 'batch',
                'caller' => 'boss',
                'status' => 400,
                'request' => '[{"jsonrpc":"2.0","id":1,"method":"ping"}]',
            ],
            [
                'name' => 'resources/subscribe on a protected resource',
                'caller' => 'ada',
                'body' => [
                    'jsonrpc' => '2.0',
                    'id' => 1,
                    'method' => 'resources/subscribe',
                    'params' => [
                        'uri' => 'todo://secret',
                    ],
                ],
                'status' => 403,
            ],
            [
                'name' => 'resources/unsubscribe on a protected resource',
                'caller' => 'ada',
                'body' => [
                    'jsonrpc' => '2.0',
                    'id' => 1,
                    'method' => 'resources/unsubscribe',
                    'params' => [
                        'uri' => 'todo://secret',
                    ],
                ],
                'status' => 403,
            ],
            [
                'name' => 'resources/read on a protected resource',
                'caller' => 'ada',
                'body' => [
                    'jsonrpc' => '2.0',
                    'id' => 1,
                    'method' => 'resources/read',
                    'params' => [
                        'uri' => 'todo://secret',
                    ],
                ],
                'status' => 403,
            ],
            [
                'name' => 'completion on a protected prompt',
                'caller' => 'ada',
                'body' => [
                    'jsonrpc' => '2.0',
                    'id' => 1,
                    'method' => 'completion/complete',
                    'params' => [
                        'ref' => [
                            'type' => 'ref/prompt',
                            'name' => 'audit',
                        ],
                        'argument' => [
                            'name' => 'a',
                            'value' => '',
                        ],
                    ],
                ],
                'status' => 403,
            ],
            [
                'name' => 'protected prompt',
                'caller' => 'ada',
                'body' => [
                    'jsonrpc' => '2.0',
                    'id' => 1,
                    'method' => 'prompts/get',
                    'params' => [
                        'name' => 'audit',
                    ],
                ],
                'status' => 403,
            ],
            [
                'name' => 'protected prompt with the role',
                'caller' => 'boss',
                'body' => [
                    'jsonrpc' => '2.0',
                    'id' => 1,
                    'method' => 'prompts/get',
                    'params' => [
                        'name' => 'audit',
                    ],
                ],
                'status' => 200,
            ],
            [
                'name' => 'invalid UTF-8',
                'caller' => 'boss',
                'requestBase64' => 'eyJqc29ucnBjIjoiMi4wIiwiaWQiOjEsIm1ldGhvZCI6InRvb2xzL2NhbGwiLCJwYXJhbXMiOnsibmFtZSI6ImFkbf9pbiJ9fQ==',
                'status' => 400,
            ],
            [
                'name' => 'completion on a protected resource template',
                'caller' => 'ada',
                'status' => 403,
                'body' => [
                    'jsonrpc' => '2.0',
                    'id' => 1,
                    'method' => 'completion/complete',
                    'params' => [
                        'ref' => [
                            'type' => 'ref/resource',
                            'uri' => 'todo://item/{id}',
                        ],
                        'argument' => [
                            'name' => 'id',
                            'value' => '1',
                        ],
                    ],
                ],
            ],
            [
                'name' => 'read of a protected resource template',
                'caller' => 'ada',
                'status' => 403,
                'body' => [
                    'jsonrpc' => '2.0',
                    'id' => 1,
                    'method' => 'resources/read',
                    'params' => [
                        'uri' => 'todo://item/7',
                    ],
                ],
            ],
            [
                'name' => 'a template serves another address',
                'caller' => 'ada',
                'status' => 200,
                'body' => [
                    'jsonrpc' => '2.0',
                    'id' => 1,
                    'method' => 'resources/read',
                    'params' => [
                        'uri' => 'doc://public',
                    ],
                ],
            ],
            [
                'name' => 'the static resource with the role',
                'caller' => 'boss',
                'status' => 200,
                'body' => [
                    'jsonrpc' => '2.0',
                    'id' => 1,
                    'method' => 'resources/read',
                    'params' => [
                        'uri' => 'doc://secret',
                    ],
                ],
            ],
            [
                'name' => 'another spelling of a static resource: doc://secret/',
                'caller' => 'ada',
                'status' => 403,
                'body' => [
                    'jsonrpc' => '2.0',
                    'id' => 1,
                    'method' => 'resources/read',
                    'params' => [
                        'uri' => 'doc://secret/',
                    ],
                ],
            ],
            [
                'name' => 'another spelling of a static resource: doc://secret?x=1',
                'caller' => 'ada',
                'status' => 403,
                'body' => [
                    'jsonrpc' => '2.0',
                    'id' => 1,
                    'method' => 'resources/read',
                    'params' => [
                        'uri' => 'doc://secret?x=1',
                    ],
                ],
            ],
            [
                'name' => 'another spelling of a static resource: doc://./secret',
                'caller' => 'ada',
                'status' => 403,
                'body' => [
                    'jsonrpc' => '2.0',
                    'id' => 1,
                    'method' => 'resources/read',
                    'params' => [
                        'uri' => 'doc://./secret',
                    ],
                ],
            ],
            [
                'name' => 'another spelling of a static resource: doc://../secret',
                'caller' => 'ada',
                'status' => 403,
                'body' => [
                    'jsonrpc' => '2.0',
                    'id' => 1,
                    'method' => 'resources/read',
                    'params' => [
                        'uri' => 'doc://../secret',
                    ],
                ],
            ],
            [
                'name' => 'another spelling of a static resource: doc:///secret',
                'caller' => 'ada',
                'status' => 403,
                'body' => [
                    'jsonrpc' => '2.0',
                    'id' => 1,
                    'method' => 'resources/read',
                    'params' => [
                        'uri' => 'doc:///secret',
                    ],
                ],
            ],
            [
                'name' => 'another spelling of a static resource: doc:/secret',
                'caller' => 'ada',
                'status' => 403,
                'body' => [
                    'jsonrpc' => '2.0',
                    'id' => 1,
                    'method' => 'resources/read',
                    'params' => [
                        'uri' => 'doc:/secret',
                    ],
                ],
            ],
            [
                'name' => 'another spelling of a static resource: doc:secret',
                'caller' => 'ada',
                'status' => 403,
                'body' => [
                    'jsonrpc' => '2.0',
                    'id' => 1,
                    'method' => 'resources/read',
                    'params' => [
                        'uri' => 'doc:secret',
                    ],
                ],
            ],
            [
                'name' => 'another spelling of a static resource: doc://%2E/secret',
                'caller' => 'ada',
                'status' => 403,
                'body' => [
                    'jsonrpc' => '2.0',
                    'id' => 1,
                    'method' => 'resources/read',
                    'params' => [
                        'uri' => 'doc://%2E/secret',
                    ],
                ],
            ],
        ],
        'resources' => [
            'doc://secret' => [
                'roles' => [
                    'owner',
                ],
            ],
            'todo://secret' => [
                'roles' => [
                    'owner',
                ],
            ],
        ],
        'prompts' => [
            'audit' => [
                'roles' => [
                    'owner',
                ],
            ],
        ],
        'resourceTemplates' => [
            'doc://{+path}' => [],
            'todo://item/{id}' => [
                'roles' => [
                    'owner',
                ],
            ],
        ],
    ];

    #[DataProvider('endpointCases')]
    public function testGate(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure(self): void}> */
    public static function endpointCases(): iterable
    {
        yield 'a good token passes the same bytes' => [static fn(self $t) => $t->letsAGoodTokenThroughWithTheSameBytes()];
        yield 'a service has no login to show' => [static fn(self $t) => $t->refusesAServiceWhereALoginIsAsked()];
        foreach (self::refused() as $name => $row) {
            yield 'refused: ' . self::named($name, $row) => [static fn(self $t) => $t->refusesBeforeTheServerRuns(...$row)];
        }
        foreach (self::bound() as $name => $row) {
            yield 'bound token: ' . self::named($name, $row) => [static fn(self $t) => $t->refusesABoundToken(...$row)];
        }
        foreach (self::allowed() as $name => $row) {
            yield 'allowed: ' . self::named($name, $row) => [static fn(self $t) => $t->answersWithTheCase(...$row)];
        }
        foreach (self::emptyBodyRefusals() as $name => $row) {
            yield 'refused by an empty body: ' . self::named($name, $row) => [static fn(self $t) => $t->refusesWithAnEmptyBody(...$row)];
        }
        yield 'refuses the body of an empty array' => [static fn(self $t) => $t->refusesTheRawBody('[]', 400)];
        yield 'refuses another host, and a GET without a token' => [static fn(self $t) => $t->refusesAnotherHostAndAGetWithoutAToken()];
        yield 'takes a token for the portless form of an address' => [static fn(self $t) => $t->takesATokenForThePortlessForm()];
        yield 'keeps the address as the audience of an empty list' => [static fn(self $t) => $t->keepsTheAddressAsTheAudienceOfAnEmptyList()];
    }

    /** @return iterable<string, array{string, array<string, mixed>, array<string, mixed>, int}> */
    public static function allowed(): iterable
    {
        yield 'a role of the caller' => ['roled', [], ['urn:zitadel:iam:user:resourceowner:id' => 't', 'urn:zitadel:iam:org:project:roles' => ['admin' => ['t' => 't']]], 200];
        yield 'a scope of the caller' => ['scoped', [], ['scope' => 'todos:delete'], 200];
        yield 'the team of the caller' => ['teamed', ['teamId' => 't'], ['urn:zitadel:iam:user:resourceowner:id' => 't'], 200];
        yield 'a login with MFA' => ['strong', [], ['amr' => ['mfa']], 200];
    }

    /** @return iterable<string, array{string, ?array<string, mixed>, int}> */
    public static function emptyBodyRefusals(): iterable
    {
        yield 'without a token' => ['plain', null, 401];
        yield 'without the scope' => ['scoped', [], 403];
        yield 'for another audience' => ['plain', ['aud' => 'https://other.test'], 401];
    }

    #[DataProvider('discoveryDocumentsAndHostsCases')]
    public function testDiscoveryDocumentsAndHosts(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure(self): void}> */
    public static function discoveryDocumentsAndHostsCases(): iterable
    {
        yield 'serves its documents' => [static fn(self $t) => $t->servesItsDocuments()];
        yield 'the same host twice' => [static fn(self $t) => $t->acceptsTheSameHostTwice()];
        foreach (self::hosts() as $name => $row) {
            yield 'host: ' . self::named($name, $row) => [static fn(self $t) => $t->treatsTheDefaultPortAsNoPort(...$row)];
        }
    }

    #[DataProvider('configurationCases')]
    public function testConfiguration(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure(self): void}> */
    public static function configurationCases(): iterable
    {
        yield 'plain http' => [static fn(self $t) => $t->refusesTheConfiguration(static fn(ZitadelAuth $auth) => new ZitadelResourceUrl('http://mcp.example.com/mcp'))];
        yield 'a small body limit' => [static fn(self $t) => $t->refusesTheConfiguration(static fn(ZitadelAuth $auth) => new ZitadelMcpEndpoint($auth, new Registry(), new ZitadelResourceUrl(self::URL), bodyLimit: 1))];
        yield 'no caller' => [static fn(self $t) => $t->refusesTheConfiguration(static fn(ZitadelAuth $auth) => new ZitadelMcpEndpoint($auth, new Registry(), new ZitadelResourceUrl(self::URL), callers: []))];
    }

    public function testASessionKeepsTheRulesOfItsServer(): void
    {
        $registry = new Registry();
        $registry->registerTool($this->tool('do', ['roles' => ['admin']]), static fn(): string => '');
        $endpoint = new ZitadelMcpEndpoint($this->auth(), $registry, new ZitadelResourceUrl(self::URL));
        $server = $this->server($registry);
        $token = $this->bearer();
        $session = $this->exchange($server, $endpoint, $token, self::initialize())->getHeaderLine('Mcp-Session-Id');
        self::assertNotSame('', $session);
        $call = self::rpc('tools/call', ['name' => 'do']);

        // The endpoint has one registry, so no header of a request can choose other rules.
        self::assertSame(403, $this->exchange($server, $endpoint, $token, $call, ['Mcp-Session-Id' => $session, 'X-Open' => '1'])->getStatusCode());
        self::assertSame(404, $this->exchange($server, $endpoint, $token, self::rpc('tools/list'), ['Mcp-Session-Id' => 'e0a2b3c4-0000-4000-8000-000000000000'])->getStatusCode());
    }

    #[DataProvider('subscriptionsAndCallersWithoutATokenCases')]
    public function testSubscriptionsAndCallersWithoutAToken(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure(self): void}> */
    public static function subscriptionsAndCallersWithoutATokenCases(): iterable
    {
        yield 'public entries only when allowed' => [static fn(self $t) => $t->listsAndCallsPublicEntriesWithoutTokenOnlyWhenAllowed()];
        yield 'lists by default' => [static fn(self $t) => $t->listsForCallersWithoutTokenByDefault()];
        yield 'a protected subscription' => [static fn(self $t) => $t->refusesAProtectedSubscription()];
        yield 'an unknown subscription' => [static fn(self $t) => $t->refusesASubscriptionTo(['nothing://x'])];
        yield 'a subscription to a protected resource of the endpoint' => [static fn(self $t) => $t->refusesASubscriptionTo(['todo://archive'])];
        foreach (['nope', 'admin', 'roled'] as $tool) {
            yield 'a call without a token: ' . $tool => [static fn(self $t) => $t->asksForALogin($tool)];
        }
    }

    public function testAStatefulSessionWorksWithTheSDKClient(): void
    {
        $registry = new Registry();
        $registry->registerTool($this->tool('do', ['scopes' => ['todos:do']]), static fn(): string => 'done');
        $endpoint = new ZitadelMcpEndpoint($this->auth(), $registry, new ZitadelResourceUrl(self::URL));
        $server = $this->server($registry);
        $response = $this->ask($server, $endpoint, $this->bearer(['scope' => 'todos:do']), 'tools/call', ['name' => 'do', 'arguments' => new \stdClass()]);

        self::assertSame(200, $response->getStatusCode());
        self::assertStringContainsString('done', (string) $response->getBody());
        self::assertStringContainsString('todos:do', (string) $endpoint->metadata()->handle($this->request())->getBody());
    }

    #[DataProvider('mCPVectorsCases')]
    public function testMCPVectors(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure(self): void}> */
    public static function mCPVectorsCases(): iterable
    {
        foreach (self::shared() as $name => $row) {
            yield 'case: ' . self::named($name, $row) => [static fn(self $t) => $t->answersAsTheSharedVectors(...$row)];
        }
        foreach (self::MCP['malformedRules'] as $at => $rule) {
            yield 'malformed: ' . json_encode($rule) . ' ' . $at => [static fn(self $t) => $t->neverReadsTheRule($rule)];
            yield 'answers the broken rule ' . json_encode($rule) . ' with 500' => [static fn(self $t) => $t->answersTheBrokenRuleWith500($rule)];
        }
    }

    public function testTheRulesAreReadOnceAndAgainAfterAChange(): void
    {
        // The registry of PHP is in memory: the endpoint looks an entry up and keeps no copy of it.
        $registry = new Registry();
        $registry->registerTool($this->tool('plain'), static fn(): string => '');
        $endpoint = new ZitadelMcpEndpoint($this->auth(), $registry, new ZitadelResourceUrl(self::URL));
        for ($i = 0; $i < 3; ++$i) {
            self::assertSame(200, $this->send($endpoint, $this->bearer(), 'tools/call', ['name' => 'plain'])->getStatusCode());
        }
        $registry->registerTool($this->tool('plain', ['roles' => ['admin']]), static fn(): string => '');

        self::assertSame(403, $this->send($endpoint, $this->bearer(), 'tools/call', ['name' => 'plain'])->getStatusCode());
    }

    #[DataProvider('aSpanCarriesTheReasonOfARefusalCases')]
    public function testASpanCarriesTheReasonOfARefusal(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure(self): void}> */
    public static function aSpanCarriesTheReasonOfARefusalCases(): iterable
    {
        yield 'a weak login' => [static fn(self $t) => $t->recordsTheReason($t->bearer(), ZitadelErrorCode::AssuranceRequired)];
        yield 'a bad token' => [static fn(self $t) => $t->recordsTheReason($t->bearer() . 'x', ZitadelErrorCode::TokenInvalid)];
        yield 'no token' => [static fn(self $t) => $t->recordsTheReason(null, ZitadelErrorCode::LoginRequired)];
    }

    public function testAnEntryOfANewKindIsFoundAfterTheFirstRead(): void
    {
        $registry = new Registry();
        $registry->registerTool($this->tool('plain'), static fn(): string => '');
        $endpoint = new ZitadelMcpEndpoint($this->auth(), $registry, new ZitadelResourceUrl(self::URL));
        self::assertSame(200, $this->send($endpoint, $this->bearer(), 'tools/call', ['name' => 'plain'])->getStatusCode());
        $registry->registerPrompt(new Prompt('late'), static fn(): string => '');

        self::assertSame(200, $this->send($endpoint, $this->bearer(), 'prompts/get', ['name' => 'late'])->getStatusCode());
    }

    #[DataProvider('theNamedEntryIsTheOneThatIsCheckedCases')]
    public function testTheNamedEntryIsTheOneThatIsChecked(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure(self): void}> */
    public static function theNamedEntryIsTheOneThatIsCheckedCases(): iterable
    {
        yield 'the entry that the server serves' => [static fn(self $t) => $t->decidesOnTheEntryThatTheServerServes()];
        foreach ([['name' => 'plain'], ['uri' => 'doc://plain'], ['ref' => []]] as $params) {
            yield 'an unknown method: ' . json_encode($params) => [static fn(self $t) => $t->refusesAnUnknownMethodThatNamesAnEntry($params)];
        }
        yield 'a method without an entry' => [static fn(self $t) => $t->passesAMethodWithoutAnEntry()];
        yield 'a public ref without a token' => [static fn(self $t) => $t->ignoresAPublicRef()];
        yield 'a plain ref with a token' => [static fn(self $t) => $t->ignoresAPlainRef()];
        yield 'a ref does not replace the entry of a resource read' => [static fn(self $t) => $t->ignoresARefOnAResourceRead()];
        yield 'arguments in another letter case: a capital name' => [static fn(self $t) => $t->refusesArgumentsInAnotherLetterCase(['City' => new \stdClass()])];
        yield 'arguments in another letter case: a nested name' => [static fn(self $t) => $t->refusesArgumentsInAnotherLetterCase(['city' => ['ZIP' => '1']])];
        yield 'another letter case of a mapped argument' => [static fn(self $t) => $t->refusesAnotherCaseOfAMappedArgument('$params.arguments.account')];
        yield 'another letter case of a mapped argument with a mark' => [static fn(self $t) => $t->refusesAnotherCaseOfAMappedArgument('$params.arguments.?account')];
    }

    public function testARoleRuleNeedsAnActiveTeam(): void
    {
        $token = $this->bearer(['urn:zitadel:iam:org:project:roles' => ['admin' => ['o' => 'o']]]);

        self::assertSame(403, $this->send($this->guard(), $token, 'tools/call', ['name' => 'roled'])->getStatusCode());
    }

    public function testEveryRoleOfARuleIsNeededInTheTeam(): void
    {
        $registry = new Registry();
        $registry->registerTool($this->tool('pair', new ZitadelPolicy(roles: ['admin', 'reader'])), static fn(): string => '');
        $endpoint = new ZitadelMcpEndpoint($this->auth(), $registry, new ZitadelResourceUrl(self::URL));
        $claims = static function (string ...$roles): array {
            $granted = [];
            foreach ($roles as $role) {
                $granted[$role] = ['acme' => 'acme'];
            }

            return ['urn:zitadel:iam:user:resourceowner:id' => 'acme', 'urn:zitadel:iam:org:project:roles' => $granted];
        };

        self::assertNotSame(403, $this->send($endpoint, $this->bearer($claims('admin', 'reader')), 'tools/call', ['name' => 'pair'])->getStatusCode());
        self::assertSame(403, $this->send($endpoint, $this->bearer($claims('admin')), 'tools/call', ['name' => 'pair'])->getStatusCode());
    }

    #[DataProvider('aResourceAddressMustBeInNormalFormCases')]
    public function testAResourceAddressMustBeInNormalForm(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure(self): void}> */
    public static function aResourceAddressMustBeInNormalFormCases(): iterable
    {
        foreach (['https://files.example/public/../secret', 'https://files.example/public/%2e%2e/secret'] as $uri) {
            yield 'not written as served, without a question: ' . json_encode($uri, JSON_UNESCAPED_SLASHES) => [static fn(self $t) => $t->refusesANonNormalAddressWithoutAsking($uri)];
        }
        foreach (['file:///docs/a/b', 'file:///docs/my%20file', 'note://AbC123', 'file:///items/a'] as $uri) {
            yield 'served: ' . json_encode($uri, JSON_UNESCAPED_SLASHES) => [static fn(self $t) => $t->readsAnAddress($uri, 200)];
        }
        // A simple expression covers one segment without a query or fragment.
        foreach ([
            'file:///items/a?x', 'file:///items/a#x', 'file:///items/a/b', 'file:///docs/a/../secret', 'file:///docs/%2e%2e/secret',
            'file:///docs/a%2Fb', 'file:///docs/%61', 'file:///docs//a', 'file:///docs/a#x', 'FILE:///docs/a', 'file:///docs/a\\b',
        ] as $uri) {
            yield 'refused: ' . json_encode($uri, JSON_UNESCAPED_SLASHES) => [static fn(self $t) => $t->readsAnAddress($uri, 403)];
        }
    }

    #[DataProvider('aTemplateDoesNotBypassTheRuleOfAResourceCases')]
    public function testATemplateDoesNotBypassTheRuleOfAResource(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure(self): void}> */
    public static function aTemplateDoesNotBypassTheRuleOfAResourceCases(): iterable
    {
        foreach (['todo://a/secret', "todo://a/secret\n", "todo://a\n", "todo://arch\tive", 'todo://a/secret?x', 'todo://a/secret/', 'todo://a//secret', 'todo://a/./secret', 'todo://a/b/../secret'] as $uri) {
            yield 'template refused: ' . json_encode($uri, JSON_UNESCAPED_SLASHES) => [static fn(self $t) => $t->readsBesideATemplate($uri, 403)];
        }
        foreach (['note://payroll?x', 'note://payroll#x'] as $uri) {
            yield 'the rule of the matched template: ' . json_encode($uri, JSON_UNESCAPED_SLASHES) => [static fn(self $t) => $t->refusesATemplateMatchWithAQueryOrFragment($uri)];
        }
        foreach (['https://files.example./admin', 'https://user@files.example/admin', 'https://user:pw@files.example/admin', 'https://files.example:443/admin', 'https://u%2Fx@files.example.:443/admin', 'note://files.example./admin', 'note://user@files.example/admin', 'note://user:pw@files.example./admin'] as $uri) {
            yield 'steps around the rule: ' . json_encode($uri, JSON_UNESCAPED_SLASHES) => [static fn(self $t) => $t->refusesAnAddressThatStepsAroundTheRule($uri)];
        }
        foreach (['note://vault', "note://va\nult", 'note://vault?x', 'note://vault/', 'note://vault//', 'note://vault#x', 'note://x/../vault', 'note://vault/.', 'note:////vault', 'note://a//b', 'note://%76ault', 'note://./vault', 'note://../vault', 'note://%2E/vault', 'NOTE://vault'] as $uri) {
            yield 'does not read the admin resource as ' . json_encode($uri, JSON_UNESCAPED_SLASHES) => [static fn(self $t) => $t->refusesTheAdminVaultAddress($uri)];
        }
        foreach (['todo://a'] as $uri) {
            yield 'template served: ' . json_encode($uri, JSON_UNESCAPED_SLASHES) => [static fn(self $t) => $t->readsBesideATemplate($uri, 200)];
        }
        foreach (['doc://secret', 'doc://secret?x=1', 'doc://./secret', 'doc://../secret', 'doc://%2E/secret', 'doc://secr%65t', 'doc://public/..', 'doc://public/%2e%2e', 'doc://a\\b', 'doc://a#b', 'DOC://public', 'doc://pub%6Cic', 'doc://a%2Fb', 'doc://a%zz'] as $uri) {
            yield 'resource refused: ' . json_encode($uri, JSON_UNESCAPED_SLASHES) => [static fn(self $t) => $t->readsBesideAResource($uri, 403)];
        }
        foreach (['doc://x/a%20b', 'doc://x/%C3%A9', 'doc://x/%c3%a9'] as $uri) {
            yield 'encoded spelling of a resource refused: ' . json_encode($uri, JSON_UNESCAPED_SLASHES) => [static fn(self $t) => $t->readsTheEncodedSpellingOfAResource($uri)];
        }
        foreach (['doc://public', 'doc://public/page'] as $uri) {
            yield 'resource served: ' . json_encode($uri, JSON_UNESCAPED_SLASHES) => [static fn(self $t) => $t->readsBesideAResource($uri, 200)];
        }
    }

    #[DataProvider('aMappingNeedsAPolicyEngineCases')]
    public function testAMappingNeedsAPolicyEngine(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure(self): void}> */
    public static function aMappingNeedsAPolicyEngineCases(): iterable
    {
        foreach (self::mapped() as $name => $row) {
            yield 'mapping: ' . self::named($name, $row) => [static fn(self $t) => $t->refusesAMappingWithoutADecider(...$row)];
        }
        yield 'the list omits it' => [static fn(self $t) => $t->omitsAMappedEntryFromTheList()];
        yield 'mapping: the public mapped tool' => [static fn(self $t) => $t->refusesThePublicMappedTool()];
    }

    #[DataProvider('anotherSiteIsRefusedCases')]
    public function testAnotherSiteIsRefused(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure(self): void}> */
    public static function anotherSiteIsRefusedCases(): iterable
    {
        foreach (self::browsers() as $name => $row) {
            yield 'origin: ' . self::named($name, $row) => [static fn(self $t) => $t->acceptsABrowserOnlyFromAKnownOrigin(...$row)];
        }
        yield 'answers the preflight' => [static fn(self $t) => $t->answersThePreflightOfAListedOriginItself()];
        yield 'parameter headers in a preflight' => [static fn(self $t) => $t->allowsTheRequestedParameterHeadersInAPreflight()];
        yield 'the default port' => [static fn(self $t) => $t->acceptsAListedOriginWithTheDefaultPort()];
        yield 'a browser reads answers and refusals' => [static fn(self $t) => $t->letsABrowserReadTheAnswersAndRefusals()];
        yield 'the preflight of the metadata' => [static fn(self $t) => $t->answersThePreflightOfTheMetadata()];
        foreach ([
            'its own origin' => [[], 'https://mcp.example.com'],
            'its own origin with the port' => [[], 'https://mcp.example.com:443'],
            'a listed origin' => [['https://app.example'], 'https://app.example'],
            'a listed origin with the port' => [['https://app.example:443'], 'https://app.example'],
            'a listed origin without the port' => [['https://app.example'], 'https://app.example:443'],
            'a listed http origin with the port' => [['http://app.example:80'], 'http://app.example'],
        ] as $label => [$origins, $origin]) {
            yield 'takes with origins ' . json_encode($origins) . ' the origin ' . $label => [static fn(self $t) => $t->takesAnOriginWithOrigins($origins, $origin)];
        }
        yield 'the parameter headers that the browser asks for, and no others' => [static fn(self $t) => $t->allowsExactlyTheParameterHeaders()];
        yield 'the preflight of a listed origin, with its exposed headers' => [static fn(self $t) => $t->answersThePreflightOfAListedOriginWithExposeAndVary()];
        yield 'a browser reads the answer of tools/list' => [static fn(self $t) => $t->letsABrowserReadAnAnswer('tools/list', 200)];
        yield 'a browser reads the 401 of logging/setLevel' => [static fn(self $t) => $t->letsABrowserReadAnAnswer('logging/setLevel', 401)];
    }

    #[DataProvider('theChallengeNamesTheScopesCases')]
    public function testTheChallengeNamesTheScopes(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure(self): void}> */
    public static function theChallengeNamesTheScopesCases(): iterable
    {
        yield 'no token' => [static fn(self $t) => $t->challengesACallerWithoutToken()];
        yield 'asks for a login' => [static fn(self $t) => $t->namesTheScopesWhenItAsksForALogin()];
        yield 'refuses a token' => [static fn(self $t) => $t->namesTheScopesWhenItRefusesAToken()];
        yield 'endpoint scopes without a token' => [static fn(self $t) => $t->namesTheScopesOfTheEndpoint(null)];
        yield 'endpoint scopes with a bad token' => [static fn(self $t) => $t->namesTheScopesOfTheEndpoint('x.y.z')];
        yield 'endpoint and entry scopes' => [static fn(self $t) => $t->joinsTheScopesOfEndpointAndEntry()];
        yield 'the scope and the login that a challenge names' => [static fn(self $t) => $t->namesTheMissingScopeAndTheNeededLogin()];
        yield 'the scope of the endpoint in a 401 of logging/setLevel' => [static fn(self $t) => $t->namesTheScopesOfTheEndpointIn401('logging/setLevel', [], null)];
        yield 'the scope of the endpoint in a 401 of a call' => [static fn(self $t) => $t->namesTheScopesOfTheEndpointIn401('tools/call', ['name' => 'plain'], null)];
        yield 'the scope of the endpoint in a 401 for another audience' => [static fn(self $t) => $t->namesTheScopesOfTheEndpointIn401('tools/call', ['name' => 'plain'], ['aud' => 'https://other.test'])];
        yield 'the scopes of the rules in a 401 of logging/setLevel' => [static fn(self $t) => $t->namesTheScopesOfTheRulesIn401('logging/setLevel', [], null)];
        yield 'the scopes of the rules in a 401 of a call' => [static fn(self $t) => $t->namesTheScopesOfTheRulesIn401('tools/call', ['name' => 'plain'], null)];
        yield 'the scopes of the rules in a 401 for another audience' => [static fn(self $t) => $t->namesTheScopesOfTheRulesIn401('tools/call', ['name' => 'plain'], ['aud' => 'https://other.test'])];
    }

    #[DataProvider('sessionOfItsUserCases')]
    public function testASessionOfItsUser(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure(self): void}> */
    public static function sessionOfItsUserCases(): iterable
    {
        yield 'a GET gives the stream to its user only' => [static fn(self $t) => $t->givesASessionToItsUserOnly('GET', 405)];
        yield 'a DELETE ends the session of its user only' => [static fn(self $t) => $t->givesASessionToItsUserOnly('DELETE', 200)];
        yield 'a session opened without a token goes to one client of the user' => [static fn(self $t) => $t->givesASessionOpenedWithoutATokenToOneClient()];
    }

    public function testASessionBelongsToOneCaller(): void
    {
        $this->keepsASessionWithTheCallerWhoOpenedIt();
    }

    public function testASessionBelongsToOneClientOfItsUser(): void
    {
        $registry = $this->catalog();
        $endpoint = new ZitadelMcpEndpoint($this->auth(), $registry, new ZitadelResourceUrl(self::URL));
        $server = $this->server($registry);
        $first = $this->bearer(['client_id' => 'first']);
        $session = $this->exchange($server, $endpoint, $first, self::initialize())->getHeaderLine('Mcp-Session-Id');
        $status = fn(string $client): int => $this->exchange($server, $endpoint, $this->bearer(['client_id' => $client]), self::rpc('tools/list'), ['Mcp-Session-Id' => $session])->getStatusCode();

        self::assertSame(200, $status('first'));
        self::assertSame(404, $status('second'));
    }

    public function testSessionsWithoutATokenAreBounded(): void
    {
        $registry = $this->catalog();
        $endpoint = new ZitadelMcpEndpoint($this->auth(), $registry, new ZitadelResourceUrl(self::URL));
        $server = $this->server($registry);
        $list = self::rpc('tools/list');
        $opened = [];
        for ($i = 0; $i < 1000; $i++) {
            $opened[] = $this->exchange($server, $endpoint, null, self::initialize())->getHeaderLine('Mcp-Session-Id');
        }
        $this->clock->advance(10);
        self::assertSame(200, $this->exchange($server, $endpoint, null, $list, ['Mcp-Session-Id' => $opened[0]])->getStatusCode());
        // One more ends the session that was used longest ago, not the one that was just used.
        $second = new ZitadelMcpEndpoint($this->auth(), $registry, new ZitadelResourceUrl(self::URL));
        self::assertSame(200, $this->exchange($server, $second, null, self::initialize())->getStatusCode());
        $status = fn(string $session): int => $this->exchange($server, $endpoint, null, $list, ['Mcp-Session-Id' => $session])->getStatusCode();
        self::assertSame(200, $status($opened[0]));
        $ended = array_values(array_filter(array_slice($opened, 1, 5), static fn(string $id): bool => $status($id) === 404));
        self::assertCount(1, $ended);
    }

    public function testASessionThatIsBeingClaimedIsNotEndedForRoom(): void
    {
        $registry = $this->catalog();
        $endpoint = new ZitadelMcpEndpoint($this->auth(), $registry, new ZitadelResourceUrl(self::URL));
        $server = $this->server($registry);
        $opened = [];
        for ($i = 0; $i < 1000; $i++) {
            $opened[] = $this->exchange($server, $endpoint, null, self::initialize())->getHeaderLine('Mcp-Session-Id');
        }
        $this->cache->addIfAbsent('zitadel:mcp:session:' . hash('sha256', Json::encode([self::URL, $opened[0]])) . ':claim', 86_400);
        self::assertSame(200, $this->exchange($server, $endpoint, null, self::initialize())->getStatusCode());

        self::assertSame(200, $this->exchange($server, $endpoint, null, self::rpc('tools/list'), ['Mcp-Session-Id' => $opened[0]])->getStatusCode());
    }

    #[DataProvider('sharedSessionVectorsCases')]
    public function testSharedSessionVectors(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure(self): void}> */
    public static function sharedSessionVectorsCases(): iterable
    {
        foreach (self::sharedSessions() as $name => $row) {
            yield 'session: ' . self::named($name, $row) => [static fn(self $t) => $t->keepsSessionsAsTheSharedEndpointVectors(...$row)];
        }
    }

    #[DataProvider('sharedURIVectorsCases')]
    public function testSharedURIVectors(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure(self): void}> */
    public static function sharedURIVectorsCases(): iterable
    {
        foreach (self::MCP_GATE['uris']['cases'] as $at => $case) {
            yield $case['uri'] . ' ' . $at => [static fn(self $t) => $t->readsAsTheVector($case)];
        }
    }

    #[DataProvider('sharedAddressVectorsCases')]
    public function testSharedAddressVectors(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure(self): void}> */
    public static function sharedAddressVectorsCases(): iterable
    {
        foreach (self::sharedAddresses() as $name => $row) {
            yield 'address: ' . self::named($name, $row) => [static fn(self $t) => $t->acceptsAddressesAsTheSharedEndpointVectors(...$row)];
        }
    }

    public function testAClientThatLogsInAfterConnectingKeepsItsSession(): void
    {
        $registry = new Registry();
        $registry->registerTool($this->tool('plain'), static fn(): string => 'ran');
        $endpoint = new ZitadelMcpEndpoint($this->auth(), $registry, new ZitadelResourceUrl(self::URL));
        $server = $this->server($registry);
        $session = ['Mcp-Session-Id' => $this->exchange($server, $endpoint, null, self::initialize())->getHeaderLine('Mcp-Session-Id')];
        self::assertSame(200, $this->exchange($server, $endpoint, null, self::rpc('tools/list'), $session)->getStatusCode());
        $call = self::rpc('tools/call', ['name' => 'plain', 'arguments' => new \stdClass()]);
        self::assertSame(401, $this->exchange($server, $endpoint, null, $call, $session)->getStatusCode());

        self::assertStringContainsString('ran', (string) $this->exchange($server, $endpoint, $this->bearer(), $call, $session)->getBody());
        self::assertSame(404, $this->exchange($server, $endpoint, $this->bearer(['sub' => 'other']), $call, $session)->getStatusCode());
    }

    #[DataProvider('sharedNoAnonymousListingVectorsCases')]
    public function testSharedNoAnonymousListingVectors(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure(self): void}> */
    public static function sharedNoAnonymousListingVectorsCases(): iterable
    {
        yield 'without a decision point' => [static fn(self $t) => $t->refusesAnonymousListing(false)];
        yield 'with a decision point' => [static fn(self $t) => $t->refusesAnonymousListing(true)];
    }

    #[DataProvider('aCallerWithoutATokenReadsAndEndsItsSessionCases')]
    public function testACallerWithoutATokenReadsAndEndsItsSession(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure(self): void}> */
    public static function aCallerWithoutATokenReadsAndEndsItsSessionCases(): iterable
    {
        foreach (self::MCP_GATE['streams'] as $at => $case) {
            yield $case['method'] . ' ' . json_encode([$case['opener'], $case['caller']]) . ' ' . $at => [static fn(self $t) => $t->readsAndEndsAsTheVector($case)];
        }
    }

    private function letsAGoodTokenThroughWithTheSameBytes(): void
    {
        $seen = null;
        $response = $this->endpoint()->process($this->call('open', []), $this->handler($seen));

        self::assertSame(200, $response->getStatusCode());
        self::assertInstanceOf(ServerRequestInterface::class, $seen);
        self::assertSame('{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"open","arguments":[]}}', (string) $seen->getBody());
        $token = $seen->getAttribute(AccessToken::class);
        self::assertInstanceOf(AccessToken::class, $token);
        self::assertSame('u', $token->getSubject());
    }

    /**
     * @param array<string, mixed> $arguments
     * @param array<string, mixed> $claims
     */
    private function refusesBeforeTheServerRuns(string $tool, array $arguments, array $claims, int $status): void
    {
        $seen = null;
        $response = $this->endpoint(broken: true)->process($this->call($tool, $arguments, $claims), $this->handler($seen));

        self::assertSame($status, $response->getStatusCode());
        self::assertNull($seen);
    }

    /** @return iterable<string, array{string, array<string, mixed>, array<string, mixed>, int}> */
    public static function refused(): iterable
    {
        yield 'another audience' => ['open', [], ['aud' => 'https://other.test'], 401];
        yield 'unknown tool' => ['nope', [], [], 403];
        yield 'missing scope' => ['scoped', [], ['scope' => 'x'], 403];
        yield 'missing role' => ['roled', [], [], 403];
        yield 'another team' => ['teamed', ['teamId' => 'other'], ['urn:zitadel:iam:user:resourceowner:id' => 't'], 403];
        yield 'weak login' => ['strong', [], [], 401];
        yield 'broken rule' => ['broken', [], [], 500];
    }

    private function refusesAServiceWhereALoginIsAsked(): void
    {
        $registry = new Registry();
        $registry->registerTool($this->tool('strong', ['login' => ['mfa' => true]]), static fn(): string => '');
        $endpoint = new ZitadelMcpEndpoint($this->auth(), $registry, new ZitadelResourceUrl(self::URL), callers: [\Zitadel\Auth\Dialect\ZitadelPrincipalKind::Service]);
        $token = $this->issuer->sign(['aud' => self::URL, 'sub' => 'job', 'client_id' => 'job'], $this->clock->now()->getTimestamp());
        $response = $this->send($endpoint, $token, 'tools/call', ['name' => 'strong']);

        self::assertSame(403, $response->getStatusCode());
        self::assertSame('', $response->getHeaderLine('WWW-Authenticate'));
    }

    private function challengesACallerWithoutToken(): void
    {
        $seen = null;
        $response = $this->endpoint()->process($this->message('{"method":"tools/list","id":1}'), $this->handler($seen));

        self::assertSame(401, $response->getStatusCode());
        self::assertSame(
            'Bearer scope="todos:delete", resource_metadata="https://mcp.example.com/.well-known/oauth-protected-resource/mcp"',
            $response->getHeaderLine('WWW-Authenticate'),
        );
    }

    private function listsAndCallsPublicEntriesWithoutTokenOnlyWhenAllowed(): void
    {
        $seen = null;
        $endpoint = $this->endpoint(listing: true);

        self::assertSame(200, $endpoint->process($this->message('{"method":"tools/list","id":1}'), $this->handler($seen))->getStatusCode());
        self::assertSame(200, $endpoint->process($this->message('{"method":"tools/call","params":{"name":"public"},"id":1}'), $this->handler($seen))->getStatusCode());
        self::assertSame(401, $endpoint->process($this->message('{"method":"tools/call","params":{"name":"open"},"id":1}'), $this->handler($seen))->getStatusCode());
    }

    private function acceptsTheSameHostTwice(): void
    {
        $seen = null;
        $request = $this->message('{}')->withHeader('Host', ['mcp.example.com', 'mcp.example.com']);

        self::assertNotSame(421, $this->endpoint()->process($request, $this->handler($seen))->getStatusCode());
    }

    /** @param list<string> $hosts */
    private function treatsTheDefaultPortAsNoPort(string $url, array $hosts, string $host, int $status): void
    {
        $endpoint = new ZitadelMcpEndpoint($this->auth(), new Registry(), new ZitadelResourceUrl($url), anonymousListing: false, hosts: $hosts);
        $seen = null;
        $response = $endpoint->process($this->message('{"method":"tools/list","id":1}')->withHeader('Host', $host), $this->handler($seen));

        self::assertSame($status, $response->getStatusCode());
    }

    /** @return iterable<string, array{string, list<string>, string, int}> */
    public static function hosts(): iterable
    {
        yield 'https in the address' => ['https://mcp.example.com:443/mcp', [], 'mcp.example.com', 401];
        yield 'https in both' => ['https://mcp.example.com:443/mcp', [], 'mcp.example.com:443', 401];
        yield 'https in the header' => ['https://mcp.example.com/mcp', [], 'mcp.example.com:443', 401];
        yield 'http in the address' => ['http://localhost:80/mcp', [], 'localhost', 401];
        yield 'in a listed host' => [self::URL, ['api.example.com:443'], 'api.example.com', 401];
        yield 'a listed host with another port' => [self::URL, ['api.example.com'], 'api.example.com:8443', 421];
        yield 'another port' => ['https://mcp.example.com:8443/mcp', [], 'mcp.example.com', 421];
        yield 'the port of another scheme' => ['https://mcp.example.com:80/mcp', [], 'mcp.example.com', 421];
        yield 'an IPv6 loopback address with its port' => ['http://[::1]:80/mcp', [], '[::1]', 401];
        yield 'an IPv6 loopback address with the default port in the header' => ['http://[::1]/mcp', [], '[::1]:80', 401];
    }

    private function listsForCallersWithoutTokenByDefault(): void
    {
        $endpoint = new ZitadelMcpEndpoint($this->auth(), $this->catalog(), new ZitadelResourceUrl(self::URL));
        $seen = null;

        self::assertSame(200, $endpoint->process($this->message('{"method":"tools/list","id":1}'), $this->handler($seen))->getStatusCode());
        self::assertSame(401, $endpoint->process($this->message('{"method":"tools/call","params":{"name":"plain"},"id":1}'), $this->handler($seen))->getStatusCode());
    }

    private function servesItsDocuments(): void
    {
        $endpoint = $this->endpoint();
        $metadata = (string) $endpoint->metadata()->handle($this->request())->getBody();

        self::assertStringContainsString('"resource":"' . self::URL . '"', $metadata);
        self::assertStringContainsString('"scopes_supported":["todos:delete"]', $metadata);
        self::assertStringContainsString('"token_endpoint"', (string) $endpoint->serverMetadata()->handle($this->request())->getBody());
        self::assertStringContainsString('/mcp/server-card', (string) $endpoint->aiCatalog()->handle($this->request())->getBody());
        self::assertSame(405, $endpoint->metadata()->handle($this->request(method: 'POST'))->getStatusCode());
    }

    /** @return iterable<string, array{array<string, mixed>}> */
    public static function shared(): iterable
    {
        foreach (self::MCP['cases'] as $case) {
            yield $case['name'] => [$case];
        }
    }

    /** @param array<string, mixed> $case */
    private function answersAsTheSharedVectors(array $case): void
    {
        $file = self::MCP;
        $registry = new Registry();
        $meta = static function (mixed $rule): ?array {
            return $rule === null ? null : [ZitadelPolicy::KEY => $rule];
        };
        foreach (Json::map($file['rules']) ?? [] as $name => $rule) {
            $registry->registerTool(new Tool($name, null, ['type' => 'object', 'properties' => [], 'required' => []], null, null, meta: $meta($rule)), static fn(): string => '');
        }
        foreach (Json::map($file['resources']) ?? [] as $uri => $rule) {
            $registry->registerResource(new ResourceDefinition($uri, 'secret', meta: $meta($rule)), static fn(): string => '');
        }
        foreach (Json::map($file['prompts']) ?? [] as $name => $rule) {
            $registry->registerPrompt(new Prompt($name, meta: $meta($rule)), static fn(): string => '');
        }
        foreach (Json::map($file['resourceTemplates']) ?? [] as $uri => $rule) {
            // The PHP SDK has no reserved expansion `{+path}`. Its closest form is `{path}`.
            $registry->registerResourceTemplate(new ResourceTemplate(str_replace('{+', '{', $uri), 'item', meta: $meta($rule)), static fn(): string => '');
        }
        $endpoint = new ZitadelMcpEndpoint($this->auth(), $registry, new ZitadelResourceUrl(self::URL), anonymousListing: true, bodyLimit: 65_536);
        $body = match (true) {
            isset($case['request']) => self::text($case['request']),
            isset($case['requestBase64']) => (string) base64_decode(self::text($case['requestBase64']), true),
            default => json_encode($case['body'], JSON_THROW_ON_ERROR | JSON_UNESCAPED_SLASHES),
        };
        // An empty object stays an object.
        $body = str_replace('"arguments":[]', '"arguments":{}', $body);
        $request = $this->message($body);
        if ($case['caller'] !== null) {
            $caller = Json::map((Json::map($file['callers']) ?? [])[self::text($case['caller'])] ?? null) ?? [];
            $now = $this->clock->now()->getTimestamp();
            $team = self::text($caller['team']);
            $roles = [];
            foreach (Json::strings($caller['roles']) as $role) {
                $roles[$role] = [$team => $team];
            }
            $request = $request->withHeader('Authorization', 'Bearer ' . $this->issuer->sign([
                'aud' => self::URL,
                'sub' => self::text($case['caller']),
                'auth_time' => $now,
                'amr' => ($caller['mfa'] ?? false) === true ? ['pwd', 'mfa'] : ['pwd'],
                'scope' => implode(' ', Json::strings($caller['scopes'])),
                'urn:zitadel:iam:user:resourceowner:id' => $team,
                ...($roles === [] ? [] : ['urn:zitadel:iam:org:project:roles' => $roles]),
            ], $now));
        }
        $seen = null;
        $names = array_keys(Json::map($file['rules']) ?? []);
        $handler = new readonly class ($names) implements RequestHandlerInterface {
            /** @param list<int|string> $names */
            public function __construct(private array $names) {}

            #[\Override]
            public function handle(ServerRequestInterface $request): ResponseInterface
            {
                $method = Json::object((string) $request->getBody())['method'] ?? null;
                $result = $method === 'tools/list'
                    ? ['tools' => array_map(static fn(int|string $name): array => ['name' => (string) $name], $this->names)]
                    : ['names' => $this->names];

                return new Response(200, [], json_encode(['result' => $result], JSON_THROW_ON_ERROR));
            }
        };
        $response = $endpoint->process($request, $handler);

        self::assertSame($case['status'], $response->getStatusCode());
        if (isset($case['contains'])) {
            self::assertStringContainsString(self::text($case['contains']), $response->getHeaderLine('WWW-Authenticate') . $response->getBody());
        }
    }

    private function refusesAMappingWithoutADecider(string $method, string $key, string $value): void
    {
        $response = $this->send($this->guard(), $this->bearer(), $method, [$key => $value]);

        self::assertSame(500, $response->getStatusCode());
    }

    /** @return iterable<string, array{string, string, string}> */
    public static function mapped(): iterable
    {
        yield 'tool' => ['tools/call', 'name', 'mapped'];
        yield 'prompt' => ['prompts/get', 'name', 'mapped'];
        yield 'resource' => ['resources/read', 'uri', 'doc://mapped'];
    }

    private function namesTheScopesWhenItAsksForALogin(): void
    {
        $response = $this->send($this->guard(), null, 'tools/call', ['name' => 'plain']);

        self::assertStringContainsString('scope="admin:all"', $response->getHeaderLine('WWW-Authenticate'));
    }

    private function namesTheScopesWhenItRefusesAToken(): void
    {
        $response = $this->send($this->guard(), $this->bearer(['aud' => 'https://other.test']), 'tools/call', ['name' => 'plain']);

        self::assertStringContainsString('scope="admin:all"', $response->getHeaderLine('WWW-Authenticate'));
    }

    private function decidesOnTheEntryThatTheServerServes(): void
    {
        $endpoint = $this->guard($this->decider());

        self::assertSame(403, $this->send($endpoint, $this->bearer(), 'tools/call', ['name' => 'admin', 'ref' => ['type' => 'ref/prompt', 'name' => 'plain']])->getStatusCode());
        foreach (['db://secret/a?x', 'db://secret/a#x', "db://secret/a\nb"] as $uri) {
            self::assertSame(403, $this->send($endpoint, $this->bearer(), 'resources/read', ['uri' => $uri])->getStatusCode(), $uri);
        }
    }

    /**
     * @param array<string, mixed> $claims
     */
    private function refusesABoundToken(array $claims): void
    {
        $response = $this->send($this->guard(), $this->bearer($claims), 'tools/call', ['name' => 'plain']);

        self::assertSame(401, $response->getStatusCode());
    }

    /** @return iterable<string, array{array<string, mixed>}> */
    public static function bound(): iterable
    {
        yield 'DPoP' => [['cnf' => ['jkt' => 'x']]];
        yield 'certificate' => [['cnf' => ['x5t#S256' => 'x']]];
    }

    private function acceptsABrowserOnlyFromAKnownOrigin(string $method, string $origin, int $status): void
    {
        $endpoint = $this->guard(origins: ['https://app.example.com']);
        $request = $this->request(method: $method)->withHeader('Host', 'mcp.example.com')->withHeader('Origin', $origin)
            ->withBody($this->factory->createStream('{"jsonrpc":"2.0","id":1,"method":"ping"}'));
        if ($method === 'POST') {
            $request = $request->withHeader('Authorization', 'Bearer ' . $this->bearer());
        } else {
            $request = $request->withHeader('Access-Control-Request-Method', 'POST');
        }
        $seen = null;

        self::assertSame($status, $endpoint->process($request, $this->handler($seen))->getStatusCode());
    }

    /** @return iterable<string, array{string, string, int}> */
    public static function browsers(): iterable
    {
        yield 'own' => ['POST', 'https://mcp.example.com', 200];
        yield 'own with the port' => ['POST', 'https://mcp.example.com:443', 200];
        yield 'listed' => ['POST', 'https://app.example.com', 200];
        yield 'listed preflight' => ['OPTIONS', 'https://app.example.com', 204];
        yield 'another' => ['POST', 'https://evil.test', 403];
        yield 'another scheme' => ['POST', 'http://mcp.example.com', 403];
        yield 'opaque' => ['POST', 'null', 403];
        yield 'another preflight' => ['OPTIONS', 'https://evil.test', 403];
        yield 'another port of its own origin' => ['POST', 'https://mcp.example.com:8443', 403];
        yield 'its own origin with a user name' => ['POST', 'https://user@mcp.example.com', 403];
        yield 'its own origin with a path' => ['POST', 'https://mcp.example.com/path', 403];
        yield 'its own origin with a trailing slash' => ['POST', 'https://mcp.example.com/', 403];
    }

    private function answersThePreflightOfAListedOriginItself(): void
    {
        $seen = null;
        $request = $this->request(method: 'OPTIONS')->withHeader('Host', 'mcp.example.com')
            ->withHeader('Origin', 'https://app.example.com')->withHeader('Access-Control-Request-Method', 'POST');

        $response = $this->guard(origins: ['https://app.example.com'])->process($request, $this->handler($seen));

        self::assertNull($seen);
        self::assertSame('https://app.example.com', $response->getHeaderLine('Access-Control-Allow-Origin'));
        self::assertSame('GET, POST, DELETE', $response->getHeaderLine('Access-Control-Allow-Methods'));
        self::assertSame(
            'Authorization, Content-Type, Accept, DPoP, Last-Event-ID, Mcp-Session-Id, Mcp-Protocol-Version, Mcp-Method, Mcp-Name',
            $response->getHeaderLine('Access-Control-Allow-Headers'),
        );
        self::assertSame('600', $response->getHeaderLine('Access-Control-Max-Age'));
    }

    private function allowsTheRequestedParameterHeadersInAPreflight(): void
    {
        $seen = null;
        $request = $this->request(method: 'OPTIONS')->withHeader('Host', 'mcp.example.com')
            ->withHeader('Origin', 'https://mcp.example.com')->withHeader('Access-Control-Request-Method', 'POST')
            ->withHeader('Access-Control-Request-Headers', 'authorization, mcp-param-region,Mcp-Param-Id , x-other');

        $allowed = $this->guard()->process($request, $this->handler($seen))->getHeaderLine('Access-Control-Allow-Headers');

        self::assertStringEndsWith('Mcp-Method, Mcp-Name, mcp-param-region, Mcp-Param-Id', $allowed);
        self::assertStringNotContainsString('x-other', $allowed);
    }

    private function acceptsAListedOriginWithTheDefaultPort(): void
    {
        $endpoint = $this->guard(origins: ['https://app.example.com:443', 'http://other.example.com:80/']);
        foreach (['https://app.example.com', 'http://other.example.com'] as $origin) {
            $request = $this->request(method: 'OPTIONS')->withHeader('Host', 'mcp.example.com')
                ->withHeader('Origin', $origin)->withHeader('Access-Control-Request-Method', 'POST');
            $seen = null;

            self::assertSame(204, $endpoint->process($request, $this->handler($seen))->getStatusCode(), $origin);
        }
    }

    private function letsABrowserReadTheAnswersAndRefusals(): void
    {
        $seen = null;
        $request = $this->call('open', [])->withHeader('Origin', 'https://app.example.com');
        $endpoint = $this->guard(origins: ['https://app.example.com']);

        foreach ([$request, $request->withoutHeader('Authorization')] as $one) {
            $response = $endpoint->process($one, $this->handler($seen));

            self::assertSame('https://app.example.com', $response->getHeaderLine('Access-Control-Allow-Origin'));
            self::assertSame('Mcp-Session-Id, WWW-Authenticate, DPoP-Nonce', $response->getHeaderLine('Access-Control-Expose-Headers'));
            self::assertContains('Origin', $response->getHeader('Vary'));
        }
    }

    private function answersThePreflightOfTheMetadata(): void
    {
        $response = $this->guard()->metadata()->handle($this->request(method: 'OPTIONS'));

        self::assertSame(204, $response->getStatusCode());
        self::assertSame('*', $response->getHeaderLine('Access-Control-Allow-Origin'));
        self::assertSame('*', $response->getHeaderLine('Access-Control-Allow-Headers'));
    }

    private function keepsASessionWithTheCallerWhoOpenedIt(): void
    {
        $registry = $this->catalog();
        $endpoint = new ZitadelMcpEndpoint($this->auth(), $registry, new ZitadelResourceUrl(self::URL));
        $server = Server::builder()->setServerInfo('t', '1')->setRegistry($registry)->setSession(new InMemorySessionStore())->build();
        $run = function (?string $token, string $method, array $message, string $session = '') use ($server, $endpoint): ResponseInterface {
            $request = $this->message($method === 'POST' ? json_encode($message, JSON_THROW_ON_ERROR) : '')->withMethod($method)
                ->withHeader('Content-Type', 'application/json')->withHeader('Accept', 'application/json, text/event-stream');
            if ($token !== null) {
                $request = $request->withHeader('Authorization', 'Bearer ' . $token);
            }
            if ($session !== '') {
                $request = $request->withHeader('Mcp-Session-Id', $session);
            }

            return $server->run(new StreamableHttpTransport($request, $this->factory, $this->factory, middleware: [$endpoint]));
        };
        $hello = ['jsonrpc' => '2.0', 'id' => 1, 'method' => 'initialize', 'params' => ['protocolVersion' => '2025-11-25', 'capabilities' => new \stdClass(), 'clientInfo' => ['name' => 'c', 'version' => '1']]];
        $list = ['jsonrpc' => '2.0', 'id' => 2, 'method' => 'tools/list'];
        $anonymous = $run(null, 'POST', $hello)->getHeaderLine('Mcp-Session-Id');
        $owned = $run($this->bearer(), 'POST', $hello)->getHeaderLine('Mcp-Session-Id');

        self::assertSame(200, $run(null, 'POST', $list, $anonymous)->getStatusCode());
        // A client opens a stream after it connects; a refusal would make it log in at once.
        self::assertSame(405, $run(null, 'GET', [], $anonymous)->getStatusCode());
        $other = $run(null, 'POST', $hello)->getHeaderLine('Mcp-Session-Id');
        self::assertSame(200, $run(null, 'DELETE', [], $other)->getStatusCode());
        self::assertSame(401, $run(null, 'POST', ['id' => 9], $anonymous)->getStatusCode());
        // A refused request claims nothing.
        self::assertSame(403, $run($this->bearer(['sub' => 'other']), 'POST', ['jsonrpc' => '2.0', 'id' => 3, 'method' => 'tools/call', 'params' => ['name' => 'roled']], $anonymous)->getStatusCode());
        self::assertSame(200, $run(null, 'POST', $list, $anonymous)->getStatusCode());
        // The first token claims the session, which then stays with its caller.
        self::assertSame(200, $run($this->bearer(), 'POST', $list, $anonymous)->getStatusCode());
        $read = ['jsonrpc' => '2.0', 'id' => 4, 'method' => 'resources/read', 'params' => ['uri' => 'doc://plain']];
        self::assertStringContainsString('"result"', (string) $run($this->bearer(), 'POST', $read, $anonymous)->getBody());
        self::assertSame(404, $run($this->bearer(['sub' => 'other']), 'POST', $list, $anonymous)->getStatusCode());
        self::assertSame(404, $run(null, 'POST', $list, $anonymous)->getStatusCode());
        self::assertSame(200, $run($this->bearer(), 'DELETE', [], $anonymous)->getStatusCode());
        self::assertSame(404, $run($this->bearer(), 'POST', $list, $anonymous)->getStatusCode());
        self::assertNotSame(200, $run(null, 'POST', $list, $owned)->getStatusCode());
        self::assertNotSame(200, $run($this->bearer(['sub' => 'other']), 'POST', $list, $owned)->getStatusCode());
        self::assertNotSame(204, $run(null, 'DELETE', [], $owned)->getStatusCode());
        self::assertSame(200, $run($this->bearer(), 'POST', $list, $owned)->getStatusCode());
    }

    /** @param array<string, mixed> $params */
    private function refusesAnUnknownMethodThatNamesAnEntry(array $params): void
    {
        self::assertSame(403, $this->send($this->guard(), $this->bearer(), 'tools/peek', $params)->getStatusCode());
        self::assertSame(401, $this->send($this->guard(listing: true), null, 'tools/peek', $params)->getStatusCode());
    }

    /** @param array<string, mixed> $case */
    private function keepsSessionsAsTheSharedEndpointVectors(array $case): void
    {
        $registry = $this->catalog();
        $endpoint = new ZitadelMcpEndpoint($this->auth(), $registry, new ZitadelResourceUrl(self::URL));
        $server = Server::builder()->setServerInfo('t', '1')->setRegistry($registry)->setSession(new InMemorySessionStore())->build();
        $run = function (mixed $caller, array $message, string $session = '') use ($server, $endpoint): ResponseInterface {
            $token = $this->tokenOf($caller);
            $request = $this->message(json_encode($message, JSON_THROW_ON_ERROR))
                ->withHeader('Content-Type', 'application/json')->withHeader('Accept', 'application/json, text/event-stream');
            if ($token !== null) {
                $request = $request->withHeader('Authorization', 'Bearer ' . $token);
            }
            if ($session !== '') {
                $request = $request->withHeader('Mcp-Session-Id', $session);
            }

            return $server->run(new StreamableHttpTransport($request, $this->factory, $this->factory, middleware: [$endpoint]));
        };
        $session = $run($case['opener'], ['jsonrpc' => '2.0', 'id' => 1, 'method' => 'initialize', 'params' => ['protocolVersion' => '2025-11-25', 'capabilities' => new \stdClass(), 'clientInfo' => ['name' => 'c', 'version' => '1']]])->getHeaderLine('Mcp-Session-Id');
        self::assertNotSame('', $session);
        foreach (self::entries($case['requests']) as $index => $step) {
            $message = ['jsonrpc' => '2.0', 'id' => 2, 'method' => $step['method']];
            if ($step['method'] === 'tools/call') {
                $message['params'] = ['name' => 'plain', 'arguments' => new \stdClass()];
            }

            self::assertSame($step['status'], $run($step['caller'], $message, $session)->getStatusCode(), 'request ' . $index);
        }
    }

    /** @return iterable<string, array{array<string, mixed>}> */
    public static function sharedSessions(): iterable
    {
        foreach (self::MCP_GATE['sessions'] as $case) {
            yield $case['name'] => [$case];
        }
    }

    /** @param array<string, mixed> $case */
    private function acceptsAddressesAsTheSharedEndpointVectors(array $case): void
    {
        $endpoint = new ZitadelMcpEndpoint(
            $this->auth(),
            new Registry(),
            new ZitadelResourceUrl(self::text($case['resource'])),
            origins: Json::strings($case['allowed']),
        );
        $request = $this->request(method: 'OPTIONS')->withHeader('Host', self::text($case['host']))
            ->withHeader('Origin', self::text($case['origin']))->withHeader('Access-Control-Request-Method', 'POST');
        $seen = null;

        self::assertSame($case['status'], $endpoint->process($request, $this->handler($seen))->getStatusCode());
    }

    /** @return iterable<string, array{array<string, mixed>}> */
    public static function sharedAddresses(): iterable
    {
        foreach (self::MCP_GATE['addresses'] as $at => $case) {
            yield $case['resource'] . ' ' . $at => [$case];
        }
    }

    /** @param \Closure(ZitadelAuth): object $build */
    private function refusesTheConfiguration(\Closure $build): void
    {
        $this->throws(ZitadelConfigInvalidException::class, fn() => $build($this->auth()));
    }

    private function refusesAProtectedSubscription(): void
    {
        self::assertSame(403, $this->send($this->guard(), $this->bearer(), 'subscriptions/listen', ['notifications' => ['resourceSubscriptions' => ['todo://secret']]])->getStatusCode());
    }

    private function asksForALogin(string $tool): void
    {
        self::assertSame(401, $this->send($this->guard(), null, 'tools/call', ['name' => $tool])->getStatusCode());
    }

    private function neverReadsTheRule(mixed $rule): void
    {
        $this->throws(ZitadelConfigInvalidException::class, static fn() => ZitadelPolicy::fromMeta($rule));
    }

    private function recordsTheReason(?string $token, ZitadelErrorCode $code): void
    {
        $registry = new Registry();
        $registry->registerTool($this->tool('strong', ['login' => ['mfa' => true]]), static fn(): string => '');
        $endpoint = new ZitadelMcpEndpoint($this->auth(), $registry, new ZitadelResourceUrl(self::URL));
        $exporter = new InMemoryExporter();
        $scope = Configurator::create()->withTracerProvider(new TracerProvider(new SimpleSpanProcessor($exporter)))->activate();
        try {
            $this->send($endpoint, $token, 'tools/call', ['name' => 'strong']);
        } finally {
            $scope->detach();
        }
        $spans = $exporter->getSpans();
        $calls = array_values(array_filter($spans, static fn(mixed $s): bool => $s instanceof SpanDataInterface && $s->getName() === ZitadelAttributes::SPAN_MCP_CALL));
        self::assertCount(1, $calls);
        self::assertInstanceOf(SpanDataInterface::class, $calls[0]);
        self::assertSame($code->value, $calls[0]->getAttributes()->get(ZitadelAttributes::ERROR_CODE));
    }

    private function passesAMethodWithoutAnEntry(): void
    {
        self::assertSame(200, $this->send($this->guard(), $this->bearer(), 'logging/setLevel', ['level' => 'info'])->getStatusCode());
    }

    private function ignoresAPublicRef(): void
    {
        self::assertSame(401, $this->send($this->guard($this->decider()), null, 'tools/call', ['name' => 'admin', 'ref' => ['name' => 'public']])->getStatusCode());
    }

    private function ignoresAPlainRef(): void
    {
        self::assertSame(403, $this->send($this->guard($this->decider()), $this->bearer(), 'tools/call', ['name' => 'roled', 'ref' => ['name' => 'plain']])->getStatusCode());
    }

    private function readsAnAddress(string $uri, int $status): void
    {
        $registry = new Registry();
        // The PHP SDK has no reserved expansion `{+name}`, so there is one template for each depth.
        foreach (['file:///docs/{a}', 'file:///docs/{a}/{b}', 'file:///items/{name}', 'note://{id}'] as $at => $template) {
            $registry->registerResourceTemplate(new ResourceTemplate($template, 't' . $at), static fn(): string => '');
        }
        $endpoint = new ZitadelMcpEndpoint($this->auth(), $registry, new ZitadelResourceUrl(self::URL));

        self::assertSame($status, $this->send($endpoint, $this->bearer(), 'resources/read', ['uri' => $uri])->getStatusCode());
    }

    private function readsBesideATemplate(string $uri, int $status): void
    {
        $registry = new Registry();
        $registry->registerResourceTemplate(new ResourceTemplate('todo://{id}/secret', 'secret', meta: \Zitadel\Auth\Policy\roles('admin')), static fn(): string => '');
        $registry->registerResourceTemplate(new ResourceTemplate('todo://{id}', 'any'), static fn(): string => '');
        $endpoint = new ZitadelMcpEndpoint($this->auth(), $registry, new ZitadelResourceUrl(self::URL));

        self::assertSame($status, $this->send($endpoint, $this->bearer(), 'resources/read', ['uri' => $uri])->getStatusCode());
    }

    private function readsTheEncodedSpellingOfAResource(string $uri): void
    {
        $registry = new Registry();
        foreach (['doc://x/a%20b', 'doc://x/%C3%A9'] as $resource) {
            $registry->registerResource(new ResourceDefinition($resource, $resource, meta: \Zitadel\Auth\Policy\roles('admin')), static fn(): string => '');
        }
        $registry->registerResourceTemplate(new ResourceTemplate('doc://{a}/{b}', 'two'), static fn(): string => '');
        $endpoint = new ZitadelMcpEndpoint($this->auth(), $registry, new ZitadelResourceUrl(self::URL));

        self::assertSame(403, $this->send($endpoint, $this->bearer(), 'resources/read', ['uri' => $uri])->getStatusCode());
    }

    private function readsBesideAResource(string $uri, int $status): void
    {
        $registry = new Registry();
        $registry->registerResource(new ResourceDefinition('doc://secret', 'secret', meta: \Zitadel\Auth\Policy\roles('admin')), static fn(): string => '');
        $registry->registerResourceTemplate(new ResourceTemplate('doc://{a}', 'one'), static fn(): string => '');
        $registry->registerResourceTemplate(new ResourceTemplate('doc://{a}/{b}', 'two'), static fn(): string => '');
        $endpoint = new ZitadelMcpEndpoint($this->auth(), $registry, new ZitadelResourceUrl(self::URL));

        self::assertSame($status, $this->send($endpoint, $this->bearer(), 'resources/read', ['uri' => $uri])->getStatusCode());
        // The rule of a second template that matches holds for the resource too.
        $registry->registerResourceTemplate(new ResourceTemplate('doc://{c}', 'three', meta: \Zitadel\Auth\Policy\roles('nobody')), static fn(): string => '');
        $endpoint = new ZitadelMcpEndpoint($this->auth(), $registry, new ZitadelResourceUrl(self::URL));
        self::assertSame(403, $this->send($endpoint, $this->bearer(), 'resources/read', ['uri' => 'doc://open'])->getStatusCode());
        $listed = $this->send($endpoint, $this->bearer(), 'resources/list', [], new Response(200, ['Content-Type' => 'application/json'], '{"jsonrpc":"2.0","id":1,"result":{"resources":[{"uri":"doc://secret"}]}}'));
        self::assertStringNotContainsString('doc://secret', (string) $listed->getBody());
    }

    private function omitsAMappedEntryFromTheList(): void
    {
        $response = $this->ask($this->server($this->catalog()), $this->guard(), $this->bearer(), 'tools/list');

        self::assertContains('plain', self::listed($response));
        self::assertNotContains('mapped', self::listed($response));
    }

    private function namesTheScopesOfTheEndpoint(?string $token): void
    {
        $endpoint = new ZitadelMcpEndpoint($this->auth(), $this->catalog(), new ZitadelResourceUrl(self::URL), scopes: [new ZitadelScope('todos:read')]);
        $response = $this->send($endpoint, $token, 'tools/call', ['name' => 'plain']);

        self::assertSame(401, $response->getStatusCode());
        self::assertStringContainsString('scope="todos:read"', $response->getHeaderLine('WWW-Authenticate'));
    }

    private function joinsTheScopesOfEndpointAndEntry(): void
    {
        $endpoint = new ZitadelMcpEndpoint($this->auth(), $this->catalog(), new ZitadelResourceUrl(self::URL), scopes: [new ZitadelScope('todos:read')]);

        self::assertStringContainsString('scope="admin:all todos:read"', $this->send($endpoint, null, 'tools/call', ['name' => 'admin'])->getHeaderLine('WWW-Authenticate'));
        // A token without a scope of the endpoint is refused before the entry, so only that scope is named.
        $refused = $this->send($endpoint, $this->bearer(), 'tools/call', ['name' => 'admin']);
        self::assertStringContainsString('scope="todos:read"', $refused->getHeaderLine('WWW-Authenticate'));
    }

    /** @param array<array-key, mixed> $case */
    private function readsAsTheVector(array $case): void
    {
        $uris = self::map(self::MCP_GATE['uris']);
        $registry = new Registry();
        foreach (self::map($uris['resources'] ?? null) as $uri => $rule) {
            $registry->registerResource(new ResourceDefinition($uri, 'fixed', meta: $rule === null ? null : [ZitadelPolicy::KEY => $rule]), static fn(): string => '');
        }
        // The PHP SDK has no reserved expansion `{+path}`, so each template has one variable for a segment.
        foreach (['doc://{path}', 'https://{host}/{page}', 'note://{host}/{page}'] as $at => $template) {
            $registry->registerResourceTemplate(new ResourceTemplate($template, 'item' . $at), static fn(): string => '');
        }
        $endpoint = new ZitadelMcpEndpoint($this->auth(), $registry, new ZitadelResourceUrl(self::URL));
        $response = $this->send($endpoint, $this->tokenOf($case['caller']), 'resources/read', ['uri' => $case['uri']]);

        self::assertSame($case['status'], $response->getStatusCode());
    }

    private function refusesAnonymousListing(bool $policy): void
    {
        $want = self::map(self::MCP_GATE['noAnonymousListing']);
        $endpoint = new ZitadelMcpEndpoint($this->auth(), $this->catalog(), new ZitadelResourceUrl(self::URL), anonymousListing: false, decider: $policy ? $this->decider() : null);

        self::assertSame($want['status'], $this->send($endpoint, null, self::text($want['method']))->getStatusCode());
    }

    /** @param array<array-key, mixed> $case */
    private function readsAndEndsAsTheVector(array $case): void
    {
        $registry = $this->catalog();
        $endpoint = new ZitadelMcpEndpoint($this->auth(), $registry, new ZitadelResourceUrl(self::URL));
        $server = $this->server($registry);
        $session = $this->exchange($server, $endpoint, $this->tokenOf($case['opener']), self::initialize())->getHeaderLine('Mcp-Session-Id');
        self::assertNotSame('', $session);
        $status = $this->exchange($server, $endpoint, $this->tokenOf($case['caller']), null, ['Mcp-Session-Id' => $session], self::text($case['method']))->getStatusCode();

        // The PHP SDK has no stream, so it answers a GET that the endpoint lets through with 405,
        // and it ends a session with 200.
        $want = match ($case['status']) {
            200 => 405,
            204 => 200,
            default => $case['status'],
        };
        self::assertSame($want, $status);
    }

    /**
     * @param array<string, mixed> $arguments
     * @param array<string, mixed> $claims
     */
    private function answersWithTheCase(string $tool, array $arguments, array $claims, int $status): void
    {
        $seen = null;
        $response = $this->endpoint()->process($this->call($tool, $arguments, $claims), $this->handler($seen));

        self::assertSame($status, $response->getStatusCode());
    }

    /** @param array<string, mixed>|null $claims */
    private function refusesWithAnEmptyBody(string $tool, ?array $claims, int $status): void
    {
        $token = $claims === null ? null : $this->bearer($claims);
        $response = $this->send($this->endpoint(), $token, 'tools/call', ['name' => $tool]);

        self::assertSame($status, $response->getStatusCode());
        self::assertSame('', (string) $response->getBody());
    }

    private function refusesTheRawBody(string $body, int $status): void
    {
        $seen = null;

        self::assertSame($status, $this->endpoint()->process($this->message($body), $this->handler($seen))->getStatusCode());
        self::assertNull($seen);
    }

    private function refusesAnotherHostAndAGetWithoutAToken(): void
    {
        $seen = null;
        $endpoint = $this->endpoint(listing: true);

        self::assertSame(421, $endpoint->process($this->message('{"jsonrpc":"2.0","id":1,"method":"ping"}')->withHeader('Host', 'evil.example'), $this->handler($seen))->getStatusCode());
        $noStream = new readonly class implements RequestHandlerInterface {
            #[\Override]
            public function handle(ServerRequestInterface $request): ResponseInterface
            {
                return new Response(405);
            }
        };

        self::assertSame(405, $endpoint->process($this->request(method: 'GET')->withHeader('Host', 'mcp.example.com'), $noStream)->getStatusCode());
    }

    private function takesATokenForThePortlessForm(): void
    {
        $endpoint = new ZitadelMcpEndpoint($this->auth(), $this->catalog(), new ZitadelResourceUrl('https://mcp.example.com:443/mcp'));

        self::assertSame(200, $this->send($endpoint, $this->bearer(), 'ping')->getStatusCode());
    }

    private function keepsTheAddressAsTheAudienceOfAnEmptyList(): void
    {
        $endpoint = new ZitadelMcpEndpoint($this->auth(), $this->catalog(), new ZitadelResourceUrl(self::URL), audiences: []);

        self::assertSame(200, $this->send($endpoint, $this->bearer(), 'ping')->getStatusCode());
    }

    private function namesTheMissingScopeAndTheNeededLogin(): void
    {
        $endpoint = $this->endpoint();

        self::assertStringContainsString('scope="todos:delete"', $this->send($endpoint, $this->bearer(), 'tools/call', ['name' => 'scoped'])->getHeaderLine('WWW-Authenticate'));
        self::assertStringContainsString('error="insufficient_user_authentication", acr_values="mfa"', $this->send($endpoint, $this->bearer(), 'tools/call', ['name' => 'strong'])->getHeaderLine('WWW-Authenticate'));
        self::assertSame('', $this->send($endpoint, $this->bearer(), 'tools/call', ['name' => 'roled'])->getHeaderLine('WWW-Authenticate'));
    }

    /**
     * @param array<array-key, mixed> $params
     * @param array<string, mixed>|null $claims
     */
    private function namesTheScopesOfTheEndpointIn401(string $method, array $params, ?array $claims): void
    {
        $endpoint = new ZitadelMcpEndpoint($this->auth(), $this->catalog(), new ZitadelResourceUrl(self::URL), scopes: [new ZitadelScope('mcp')]);
        $response = $this->send($endpoint, $claims === null ? null : $this->bearer($claims), $method, $params);

        self::assertSame(401, $response->getStatusCode());
        self::assertMatchesRegularExpression('/scope="mcp[ "]/', $response->getHeaderLine('WWW-Authenticate'));
    }

    /**
     * @param array<array-key, mixed> $params
     * @param array<string, mixed>|null $claims
     */
    private function namesTheScopesOfTheRulesIn401(string $method, array $params, ?array $claims): void
    {
        $response = $this->send($this->endpoint(), $claims === null ? null : $this->bearer($claims), $method, $params);

        self::assertSame(401, $response->getStatusCode());
        self::assertStringContainsString('scope="todos:delete"', $response->getHeaderLine('WWW-Authenticate'));
    }

    private function givesASessionToItsUserOnly(string $method, int $ownerStatus): void
    {
        $registry = $this->catalog();
        $endpoint = new ZitadelMcpEndpoint($this->auth(), $registry, new ZitadelResourceUrl(self::URL));
        $server = $this->server($registry);
        $session = $this->exchange($server, $endpoint, $this->bearer(['sub' => 'alice']), self::initialize())->getHeaderLine('Mcp-Session-Id');
        self::assertNotSame('', $session);
        $use = fn(?string $token, string $id = ''): int => $this->exchange($server, $endpoint, $token, null, ['Mcp-Session-Id' => $id === '' ? $session : $id], $method)->getStatusCode();

        self::assertSame($ownerStatus, $use($this->bearer(['sub' => 'alice'])));
        self::assertSame(404, $use($this->bearer(['sub' => 'bob'])));
        self::assertSame(404, $use($this->bearer(['sub' => 'alice']), 'e0a2b3c4-0000-4000-8000-000000000000'));
        self::assertSame(404, $use(null));
    }

    private function givesASessionOpenedWithoutATokenToOneClient(): void
    {
        $registry = $this->catalog();
        $endpoint = new ZitadelMcpEndpoint($this->auth(), $registry, new ZitadelResourceUrl(self::URL));
        $server = $this->server($registry);
        $session = $this->exchange($server, $endpoint, null, self::initialize())->getHeaderLine('Mcp-Session-Id');
        $status = fn(string $client): int => $this->exchange($server, $endpoint, $this->bearer(['sub' => 'alice', 'client_id' => $client]), self::rpc('tools/list'), ['Mcp-Session-Id' => $session])->getStatusCode();

        self::assertSame(200, $status('first'));
        self::assertSame(404, $status('second'));
        self::assertSame(200, $status('first'));
    }

    /** @param list<string> $uris */
    private function refusesASubscriptionTo(array $uris): void
    {
        self::assertSame(403, $this->send($this->guard(), $this->bearer(), 'subscriptions/listen', ['notifications' => ['resourceSubscriptions' => $uris]])->getStatusCode());
    }

    private function refusesANonNormalAddressWithoutAsking(string $uri): void
    {
        $endpoint = new ZitadelMcpEndpoint($this->auth(), $this->catalog(), new ZitadelResourceUrl(self::URL), decider: $this->decider());

        self::assertSame(403, $this->send($endpoint, $this->bearer(), 'resources/read', ['uri' => $uri])->getStatusCode());
        self::assertSame(403, $this->send($endpoint, $this->bearer(), 'resources/subscribe', ['uri' => $uri])->getStatusCode());
        self::assertSame([], $this->asked);
    }

    private function refusesATemplateMatchWithAQueryOrFragment(string $uri): void
    {
        $registry = new Registry();
        $registry->registerResourceTemplate(new ResourceTemplate('note://{id}', 'payroll', meta: \Zitadel\Auth\Policy\roles('admin')), static fn(): string => '');
        $endpoint = new ZitadelMcpEndpoint($this->auth(), $registry, new ZitadelResourceUrl(self::URL));

        self::assertSame(401, $this->send($endpoint, null, 'resources/read', ['uri' => $uri])->getStatusCode());
        self::assertSame(403, $this->send($endpoint, $this->bearer(), 'resources/read', ['uri' => $uri])->getStatusCode());
    }

    private function refusesAnAddressThatStepsAroundTheRule(string $uri): void
    {
        $registry = new Registry();
        $registry->registerResource(new ResourceDefinition('https://files.example/admin', 'admin', meta: \Zitadel\Auth\Policy\roles('admin')), static fn(): string => '');
        $registry->registerResource(new ResourceDefinition('note://files.example/admin', 'note', meta: \Zitadel\Auth\Policy\roles('admin')), static fn(): string => '');
        $endpoint = new ZitadelMcpEndpoint($this->auth(), $registry, new ZitadelResourceUrl(self::URL));

        foreach (['resources/read', 'resources/subscribe'] as $method) {
            self::assertSame(401, $this->send($endpoint, null, $method, ['uri' => $uri])->getStatusCode());
            self::assertSame(403, $this->send($endpoint, $this->bearer(), $method, ['uri' => $uri])->getStatusCode());
        }
    }

    private function refusesTheAdminVaultAddress(string $uri): void
    {
        $registry = new Registry();
        $registry->registerResource(new ResourceDefinition('note://vault', 'vault', meta: \Zitadel\Auth\Policy\roles('admin')), static fn(): string => '');
        $registry->registerResourceTemplate(new ResourceTemplate('note://{id}', 'any'), static fn(): string => '');
        $endpoint = new ZitadelMcpEndpoint($this->auth(), $registry, new ZitadelResourceUrl(self::URL));

        self::assertSame(403, $this->send($endpoint, $this->bearer(), 'resources/read', ['uri' => $uri])->getStatusCode());
    }

    private function answersTheBrokenRuleWith500(mixed $rule): void
    {
        $registry = new Registry();
        $registry->registerTool(new Tool('malformed', null, ['type' => 'object', 'properties' => [], 'required' => []], null, null, meta: [ZitadelPolicy::KEY => $rule]), static fn(): string => '');
        $endpoint = new ZitadelMcpEndpoint($this->auth(), $registry, new ZitadelResourceUrl(self::URL));

        self::assertSame(500, $this->send($endpoint, $this->bearer(), 'tools/call', ['name' => 'malformed'])->getStatusCode());
    }

    private function refusesThePublicMappedTool(): void
    {
        $mapping = (new ZitadelPolicy(coaz: [new ZitadelCoazEvaluation('secret', new ZitadelCoazResource('doc', 'x'))]))->meta()[ZitadelPolicy::COAZ_KEY];
        $registry = new Registry();
        $registry->registerTool($this->tool('pubmapped', new ZitadelPolicy(public: true), $mapping), static fn(): string => '');
        $endpoint = new ZitadelMcpEndpoint($this->auth(), $registry, new ZitadelResourceUrl(self::URL));

        self::assertSame(500, $this->send($endpoint, $this->bearer(), 'tools/call', ['name' => 'pubmapped'])->getStatusCode());
    }

    /** @param list<string> $origins */
    private function takesAnOriginWithOrigins(array $origins, string $origin): void
    {
        $seen = null;
        $request = $this->message('{"jsonrpc":"2.0","id":1,"method":"tools/list"}')->withHeader('Origin', $origin);
        $response = $this->guard(listing: true, origins: $origins)->process($request, $this->handler($seen));

        self::assertSame(200, $response->getStatusCode());
        self::assertSame($origin, $response->getHeaderLine('Access-Control-Allow-Origin'));
    }

    private function allowsExactlyTheParameterHeaders(): void
    {
        $seen = null;
        $request = $this->request(method: 'OPTIONS')->withHeader('Host', 'mcp.example.com')
            ->withHeader('Origin', 'https://mcp.example.com')->withHeader('Access-Control-Request-Method', 'POST')
            ->withHeader('Access-Control-Request-Headers', 'content-type, mcp-param-region, x-evil, Mcp-Param-Tenant-Id, mcp-param-, mcp-param-a b');

        self::assertSame(
            'Authorization, Content-Type, Accept, DPoP, Last-Event-ID, Mcp-Session-Id, Mcp-Protocol-Version, Mcp-Method, Mcp-Name, mcp-param-region, Mcp-Param-Tenant-Id',
            $this->guard()->process($request, $this->handler($seen))->getHeaderLine('Access-Control-Allow-Headers'),
        );
    }

    private function answersThePreflightOfAListedOriginWithExposeAndVary(): void
    {
        $seen = null;
        $endpoint = $this->guard(origins: ['https://app.example.com']);
        $listed = $endpoint->process($this->request(method: 'OPTIONS')->withHeader('Host', 'mcp.example.com')
            ->withHeader('Origin', 'https://app.example.com')->withHeader('Access-Control-Request-Method', 'POST'), $this->handler($seen));
        $other = $endpoint->process($this->request(method: 'OPTIONS')->withHeader('Host', 'mcp.example.com')
            ->withHeader('Origin', 'https://evil.example')->withHeader('Access-Control-Request-Method', 'POST'), $this->handler($seen));

        self::assertSame(204, $listed->getStatusCode());
        self::assertSame('Mcp-Session-Id, WWW-Authenticate, DPoP-Nonce', $listed->getHeaderLine('Access-Control-Expose-Headers'));
        self::assertContains('Origin', $listed->getHeader('Vary'));
        self::assertSame(403, $other->getStatusCode());
        self::assertNull($seen);
    }

    private function letsABrowserReadAnAnswer(string $method, int $status): void
    {
        $seen = null;
        $request = $this->message(json_encode(['jsonrpc' => '2.0', 'id' => 1, 'method' => $method], JSON_THROW_ON_ERROR))->withHeader('Origin', 'https://app.example');
        $response = $this->guard(listing: true, origins: ['https://app.example'])->process($request, $this->handler($seen));

        self::assertSame($status, $response->getStatusCode());
        self::assertSame('https://app.example', $response->getHeaderLine('Access-Control-Allow-Origin'));
        self::assertSame('Mcp-Session-Id, WWW-Authenticate, DPoP-Nonce', $response->getHeaderLine('Access-Control-Expose-Headers'));
        self::assertContains('Origin', $response->getHeader('Vary'));
    }

    private function ignoresARefOnAResourceRead(): void
    {
        $endpoint = $this->guard();

        self::assertSame(403, $this->send($endpoint, $this->bearer(), 'resources/read', ['uri' => 'doc://admin', 'ref' => ['type' => 'ref/prompt', 'name' => 'plain']])->getStatusCode());
    }

    /** @param array<array-key, mixed> $arguments */
    private function refusesArgumentsInAnotherLetterCase(array $arguments): void
    {
        $registry = new Registry();
        $registry->registerTool(new Tool('typed', null, ['type' => 'object', 'properties' => ['city' => ['type' => 'object', 'properties' => ['zip' => ['type' => 'string']]]], 'required' => []], null, null), static fn(): string => '');
        $endpoint = new ZitadelMcpEndpoint($this->auth(), $registry, new ZitadelResourceUrl(self::URL));

        self::assertSame(400, $this->send($endpoint, $this->bearer(), 'tools/call', ['name' => 'typed', 'arguments' => $arguments])->getStatusCode());
    }

    private function refusesAnotherCaseOfAMappedArgument(string $id): void
    {
        $mapping = (new ZitadelPolicy(coaz: [new ZitadelCoazEvaluation('pay', new ZitadelCoazResource('account', $id))]))->meta()[ZitadelPolicy::COAZ_KEY];
        $registry = new Registry();
        $registry->registerTool($this->tool('pay', null, $mapping), static fn(): string => '');
        $endpoint = new ZitadelMcpEndpoint($this->auth(), $registry, new ZitadelResourceUrl(self::URL), decider: $this->decider());

        self::assertSame(400, $this->send($endpoint, $this->bearer(), 'tools/call', ['name' => 'pay', 'arguments' => ['Account' => '1']])->getStatusCode());
    }

    public function testAToolThatNeedsDPoP(): void
    {
        $sender = new ZitadelDPoPSender(DpopKeys::es256(), $this->clock);
        $endpoint = $this->dpopEndpoint([$this->dpopChecker(allowBearer: true)]);
        $bound = $this->boundTo($sender);
        $plain = $this->bearer();
        $cases = [
            'a proven call' => ['DPoP', $bound, 'proof', 200, '', ''],
            'a plain tool' => ['DPoP', $bound, 'plain', 200, '', ''],
            'bearer on a plain tool' => ['Bearer', $plain, 'plain', 200, '', ''],
            'a public tool' => ['', '', 'open', 200, '', ''],
            'a bearer token' => ['Bearer', $plain, 'proof', 401, 'DPoP error="invalid_token"', 'Bearer'],
            'no token' => ['', '', 'proof', 401, 'DPoP scope="pay", resource_metadata=', 'Bearer'],
            'a stolen token' => ['Bearer', $bound, 'open', 401, 'Bearer error="invalid_token"', ''],
            'a missing scope' => ['DPoP', $bound, 'pay', 403, 'DPoP error="insufficient_scope", scope="pay"', 'Bearer'],
            'no token, plain tool' => ['', '', 'plain', 401, 'Bearer scope="pay", resource_metadata=', ''],
        ];
        foreach ($cases as $name => [$scheme, $token, $tool, $status, $says, $not]) {
            $response = $this->toolCall($endpoint, $sender, $scheme, $token, $tool);
            $challenges = implode("\n", $response->getHeader('WWW-Authenticate'));

            self::assertSame($status, $response->getStatusCode(), $name . ': ' . $challenges);
            self::assertStringContainsString($says, $challenges, $name);
            if ($not !== '') {
                self::assertStringNotContainsString($not, $challenges, $name);
            }
        }

        (function (): void {
            $sealer = new ZitadelSealer([new ZitadelSecret(str_repeat('k', 32))]);
            $sender = new ZitadelDPoPSender(DpopKeys::es256(), $this->clock);
            $endpoint = $this->dpopEndpoint([new ZitadelDPoPChecker(
                new ZitadelReplayGuard($this->cache),
                $this->clock,
                window: new \DateInterval('PT60S'),
                nonce: $sealer,
                allowBearer: true,
            )]);
            // A nonce that is halfway through its life comes back with the next one.
            $nonce = $sealer->seal('dpop-nonce', (string) ($this->clock->now()->getTimestamp() - 45));
            foreach (['plain' => 200, 'pay' => 403] as $tool => $status) {
                $response = $this->toolCall($endpoint, $sender, 'DPoP', $this->boundTo($sender), $tool, $nonce);

                self::assertSame($status, $response->getStatusCode(), $tool);
                self::assertNotSame('', $response->getHeaderLine('DPoP-Nonce'), $tool);
            }
        })();
    }

    public function testAToolThatNeedsDPoPAnswers429ToAUserWithTooManyUnexpiredProofs(): void
    {
        $sender = new ZitadelDPoPSender(DpopKeys::es256(), $this->clock);
        $checker = new ZitadelDPoPChecker(new ZitadelReplayGuard($this->cache), $this->clock, allowBearer: true, maxProofsPerUser: 1);
        $endpoint = $this->dpopEndpoint([$checker]);
        $bound = $this->boundTo($sender);
        $this->toolCall($endpoint, $sender, 'DPoP', $bound, 'plain');

        $response = $this->toolCall($endpoint, $sender, 'DPoP', $bound, 'plain');

        self::assertSame(429, $response->getStatusCode());
        self::assertSame('5', $response->getHeaderLine('Retry-After'));
        self::assertSame('', $response->getHeaderLine('WWW-Authenticate'));
    }

    public function testABrowserReadsTheNonce(): void
    {
        $sender = new ZitadelDPoPSender(DpopKeys::es256(), $this->clock);
        $sealer = new ZitadelSealer([new ZitadelSecret(str_repeat('k', 32))]);
        $endpoint = $this->dpopEndpoint([new ZitadelDPoPChecker(
            new ZitadelReplayGuard($this->cache),
            $this->clock,
            window: new \DateInterval('PT60S'),
            nonce: $sealer,
            allowBearer: true,
        )]);
        $seen = null;

        $response = $this->toolCall($endpoint, $sender, 'DPoP', $this->boundTo($sender), 'proof');

        self::assertSame(401, $response->getStatusCode());
        self::assertStringContainsString('DPoP error="use_dpop_nonce"', implode("\n", $response->getHeader('WWW-Authenticate')));
        self::assertNotSame('', $response->getHeaderLine('DPoP-Nonce'));
        $browser = $endpoint->process($this->request(method: 'DELETE')->withHeader('Host', 'mcp.example.com')->withHeader('Origin', 'https://mcp.example.com'), $this->handler($seen));
        self::assertSame(200, $browser->getStatusCode(), $browser->getHeaderLine('WWW-Authenticate'));
        self::assertStringContainsString('DPoP-Nonce', $browser->getHeaderLine('Access-Control-Expose-Headers'));
    }

    public function testAGateWithoutBearerTokens(): void
    {
        try {
            $this->dpopEndpoint([$this->dpopChecker()]);
            self::fail('anonymous listing');
        } catch (ZitadelConfigInvalidException) {
            $this->addToAssertionCount(1);
        }
        $sender = new ZitadelDPoPSender(DpopKeys::es256(), $this->clock);
        $endpoint = $this->dpopEndpoint([$this->dpopChecker()], listing: false);
        $bound = $this->boundTo($sender);
        $cases = [
            'a proven call' => ['DPoP', $bound, 'plain', 200, ''],
            'a public rule' => ['DPoP', $bound, 'open', 500, ''],
            'a bearer token' => ['Bearer', $this->bearer(), 'plain', 401, 'DPoP error="invalid_token"'],
            'no token' => ['', '', 'open', 401, 'DPoP scope="pay", resource_metadata='],
        ];
        foreach ($cases as $name => [$scheme, $token, $tool, $status, $says]) {
            $response = $this->toolCall($endpoint, $sender, $scheme, $token, $tool);
            $challenges = implode("\n", $response->getHeader('WWW-Authenticate'));

            self::assertSame($status, $response->getStatusCode(), $name . ': ' . $challenges);
            self::assertStringContainsString($says, $challenges, $name);
            self::assertStringNotContainsString('Bearer ', $challenges, $name);
        }
        $document = (string) $endpoint->metadata()->handle($this->request())->getBody();
        self::assertStringContainsString('"dpop_bound_access_tokens_required":true', $document);
    }

    public function testADPoPRuleNeedsAChecker(): void
    {
        $sender = new ZitadelDPoPSender(DpopKeys::es256(), $this->clock);

        $response = $this->toolCall($this->dpopEndpoint([]), $sender, 'Bearer', $this->bearer(), 'proof');

        self::assertSame(500, $response->getStatusCode());
    }

    /** @param list<ZitadelProofCheckerInterface> $proofs */
    private function dpopEndpoint(array $proofs, bool $listing = true): ZitadelMcpEndpoint
    {
        $registry = new Registry();
        $rules = [
            'pay' => new ZitadelPolicy(scopes: ['pay'], proof: ZitadelProof::DPoP),
            'proof' => new ZitadelPolicy(proof: ZitadelProof::DPoP),
            'plain' => null,
            'open' => new ZitadelPolicy(public: true),
        ];
        foreach ($rules as $name => $rule) {
            $registry->registerTool(
                new Tool($name, null, ['type' => 'object', 'properties' => [], 'required' => []], null, null, meta: $rule?->meta()),
                static fn(): string => 'ran',
            );
        }

        return new ZitadelMcpEndpoint($this->auth(), $registry, new ZitadelResourceUrl(self::URL), anonymousListing: $listing, proofs: $proofs);
    }

    private function dpopChecker(bool $allowBearer = false): ZitadelDPoPChecker
    {
        return new ZitadelDPoPChecker(new ZitadelReplayGuard($this->cache), $this->clock, allowBearer: $allowBearer);
    }

    private function boundTo(ZitadelDPoPSender $sender): string
    {
        return $this->bearer(['cnf' => ['jkt' => $sender->thumbprint]]);
    }

    private function toolCall(
        ZitadelMcpEndpoint $endpoint,
        ZitadelDPoPSender $sender,
        string $scheme,
        string $token,
        string $tool,
        ?string $nonce = null,
    ): ResponseInterface {
        $body = json_encode(['jsonrpc' => '2.0', 'id' => 1, 'method' => 'tools/call', 'params' => ['name' => $tool]], JSON_THROW_ON_ERROR);
        $request = $this->message($body);
        if ($scheme === 'DPoP') {
            // The `htu` is the resource address, wherever the endpoint is mounted.
            $proven = $sender->prove(new Request('POST', self::URL), new ZitadelAccessToken($token), $nonce);
            $request = $request->withHeader('DPoP', $proven->getHeaderLine('DPoP'))->withHeader('Authorization', 'DPoP ' . $token);
        } elseif ($scheme !== '') {
            $request = $request->withHeader('Authorization', $scheme . ' ' . $token);
        }
        self::assertInstanceOf(ServerRequestInterface::class, $request);
        $handler = self::createStub(RequestHandlerInterface::class);
        $handler->method('handle')->willReturn(new Response(200, [], 'passed'));

        return $endpoint->process($request, $handler);
    }

    #[DataProvider('decisionOptionCases')]
    public function testDecisionOptions(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure(self): void}> */
    public static function decisionOptionCases(): iterable
    {
        yield 'both a decider and an AuthZEN address' => [static fn(self $t) => $t->refusesTwoDeciders()];
        yield 'an empty AuthZEN address' => [static fn(self $t) => $t->refusesAnEmptyAddress()];
        yield 'an AuthZEN address alone builds the decider' => [static fn(self $t) => $t->buildsTheAuthZenDecider()];
    }

    private function refusesTwoDeciders(): void
    {
        $this->throws(ZitadelConfigInvalidException::class, fn() => new ZitadelMcpEndpoint($this->auth(), $this->catalog(), new ZitadelResourceUrl(self::URL), decider: $this->decider(), authzen: 'https://pdp.example.com'));
    }

    private function refusesAnEmptyAddress(): void
    {
        $this->throws(ZitadelConfigInvalidException::class, fn() => new ZitadelMcpEndpoint($this->auth(), $this->catalog(), new ZitadelResourceUrl(self::URL), authzen: ''));
    }

    private function buildsTheAuthZenDecider(): void
    {
        $endpoint = new ZitadelMcpEndpoint($this->auth(), $this->catalog(), new ZitadelResourceUrl(self::URL), authzen: 'https://pdp.example.com');
        $decider = new \ReflectionProperty(ZitadelMcpEndpoint::class, 'decider')->getValue($endpoint);

        self::assertInstanceOf(ZitadelAuthZenDecider::class, $decider);
    }
}
