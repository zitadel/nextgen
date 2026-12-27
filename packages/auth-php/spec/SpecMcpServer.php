<?php

declare(strict_types=1);

namespace Zitadel\Auth\Spec;

use Mcp\Schema\Tool;
use Mcp\Server\Capability\Registry;
use Mcp\Server\RequestContext;
use Mcp\Server\Server;
use Mcp\Server\Transport\StreamableHttpTransport;
use Nyholm\Psr7\Factory\Psr17Factory;
use Psr\Http\Message\ResponseInterface;
use Psr\Http\Message\ServerRequestInterface;
use Psr\Http\Server\RequestHandlerInterface;
use Zitadel\Auth\AuthZen\ZitadelAuthZenDecider;
use Zitadel\Auth\Identifier\ZitadelResourceUrl;
use Zitadel\Auth\Policy\ZitadelMcpEndpoint;
use Zitadel\Auth\Policy\ZitadelPolicy;

/**
 * An MCP server of the official SDK behind the endpoint of the library.
 */
final class SpecMcpServer implements RequestHandlerInterface
{
    public const string ADDRESS = 'https://mcp.example.com/mcp';

    public private(set) ZitadelMcpEndpoint $endpoint;

    /** @var list<string> the tools that ran */
    public array $ran = [];

    private readonly Server $server;

    private ?string $session = null;

    /** @param array<string, ZitadelPolicy|null> $tools the access rule of each tool */
    public function __construct(SpecFixture $app, array $tools, bool $decide = false)
    {
        $registry = new Registry();
        foreach ($tools as $name => $rule) {
            $registry->registerTool(
                new Tool($name, null, ['type' => 'object', 'properties' => [], 'required' => []], null, null, meta: $rule?->meta()),
                function (RequestContext $context) use ($name): string {
                    $this->ran[] = $name;

                    return 'caller ' . $this->callerOf($context);
                },
            );
        }
        $this->endpoint = new ZitadelMcpEndpoint(
            $app->auth,
            $registry,
            new ZitadelResourceUrl(self::ADDRESS),
            decider: $decide ? new ZitadelAuthZenDecider($app->auth, $app->server . '/mcp') : null,
        );
        $this->server = Server::builder()->setServerInfo('spec', '1.0')->setRegistry($registry)->build();
        $app->router->hosts['mcp.example.com'] = $this;
    }

    private function callerOf(RequestContext $context): string
    {
        return $this->endpoint->caller($context)->id->value ?? 'none';
    }

    #[\Override]
    public function handle(ServerRequestInterface $request): ResponseInterface
    {
        if (str_starts_with($request->getUri()->getPath(), '/.well-known/')) {
            return $this->endpoint->metadata()->handle($request);
        }
        $factory = new Psr17Factory();

        return $this->server->run(new StreamableHttpTransport($request, $factory, $factory, middleware: [$this->endpoint]));
    }

    /**
     * Sends one message like an MCP client, in a session that it starts first.
     *
     * @param \Closure(\Psr\Http\Message\RequestInterface): ResponseInterface $send
     * @param array<string, mixed> $params
     */
    public function call(\Closure $send, string $method, array $params = []): ResponseInterface
    {
        $this->session ??= $send($this->message('initialize', [
            'protocolVersion' => '2025-06-18', 'capabilities' => new \stdClass(), 'clientInfo' => ['name' => 'spec', 'version' => '1'],
        ]))->getHeaderLine('Mcp-Session-Id');

        return $send($this->message($method, $params));
    }

    /** @param array<string, mixed> $params */
    private function message(string $method, array $params): \Psr\Http\Message\RequestInterface
    {
        $headers = ['Content-Type' => 'application/json', 'Accept' => 'application/json, text/event-stream'];
        if ($this->session !== null && $this->session !== '') {
            $headers['Mcp-Session-Id'] = $this->session;
        }

        return new \Nyholm\Psr7\Request('POST', self::ADDRESS, $headers, (string) json_encode(
            ['jsonrpc' => '2.0', 'id' => 1, 'method' => $method, 'params' => $params === [] ? new \stdClass() : $params],
        ));
    }
}
